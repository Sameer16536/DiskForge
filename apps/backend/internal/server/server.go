package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/Sameer16536/go-boilerplate/internal/config"
	"github.com/Sameer16536/go-boilerplate/internal/database"
	"github.com/Sameer16536/go-boilerplate/internal/lib/job"
	loggerPkg "github.com/Sameer16536/go-boilerplate/internal/logger"
	"github.com/newrelic/go-agent/v3/integrations/nrredis-v9"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"
)

type Server struct {
	Config        *config.Config
	Logger        *zerolog.Logger
	LoggerService *loggerPkg.LoggerService
	DB            *database.Database
	Redis         *redis.Client
	httpServer    *http.Server
	Job           *job.JobService
}

// New initializes the Server with optional database, Redis, and background job services.
// When cfg.Primary.Standalone is true, Postgres and Redis/Asynq are skipped so local
// storage, RAR extraction, and virus scanning work without external infrastructure.
func New(cfg *config.Config, logger *zerolog.Logger, loggerService *loggerPkg.LoggerService) (*Server, error) {
	var db *database.Database
	var err error
	if !cfg.Primary.Standalone {
		db, err = database.New(cfg, logger, loggerService)
		if err != nil {
			return nil, fmt.Errorf("failed to initialize database: %w", err)
		}
	} else {
		logger.Info().Msg("standalone mode enabled: skipping PostgreSQL initialization")
	}

	var redisClient *redis.Client
	var jobService *job.JobService
	if !cfg.Primary.Standalone {
		// Redis client with New Relic integration
		redisClient = redis.NewClient(&redis.Options{
			Addr: cfg.Redis.Address,
		})

		// Add New Relic Redis hooks if available
		if loggerService != nil && loggerService.GetApplication() != nil {
			redisClient.AddHook(nrredis.NewHook(redisClient.Options()))
		}

		// Test Redis connection
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := redisClient.Ping(ctx).Err(); err != nil {
			logger.Error().Err(err).Msg("failed to connect to Redis, continuing without Redis")
			_ = redisClient.Close()
			redisClient = nil
		} else {
			jobService = job.NewJobService(logger, cfg)
			jobService.InitHandlers(cfg, logger)
			if err := jobService.Start(); err != nil {
				jobService.Stop()
				_ = redisClient.Close()
				if db != nil {
					_ = db.Close()
				}
				return nil, fmt.Errorf("start background job server: %w", err)
			}
		}
	} else {
		logger.Info().Msg("standalone mode enabled: skipping Redis and background job server")
	}

	server := &Server{
		Config:        cfg,
		Logger:        logger,
		LoggerService: loggerService,
		DB:            db,
		Redis:         redisClient,
		Job:           jobService,
	}

	return server, nil
}

func (s *Server) SetupHTTPServer(handler http.Handler) {
	addr := net.JoinHostPort(s.Config.Server.Host, s.Config.Server.Port)
	s.httpServer = &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Duration(s.Config.Server.ReadTimeout) * time.Second,
		WriteTimeout:      time.Duration(s.Config.Server.WriteTimeout) * time.Second,
		IdleTimeout:       time.Duration(s.Config.Server.IdleTimeout) * time.Second,
	}
}

func (s *Server) Start() error {
	if s.httpServer == nil {
		return errors.New("HTTP server not initialized")
	}

	s.Logger.Info().
		Str("addr", s.httpServer.Addr).
		Str("env", s.Config.Primary.Env).
		Msg("starting server")

	return s.httpServer.ListenAndServe()
}

// Shutdown gracefully stops all initialized components without aborting on the first error.
func (s *Server) Shutdown(ctx context.Context) error {
	var errs []error

	if s.httpServer != nil {
		if err := s.httpServer.Shutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("failed to shutdown HTTP server: %w", err))
		}
	}

	if s.Job != nil {
		done := make(chan struct{})
		go func() {
			s.Job.Stop()
			close(done)
		}()
		select {
		case <-done:
		case <-ctx.Done():
			errs = append(errs, fmt.Errorf("timed out stopping job service: %w", ctx.Err()))
		}
	}

	if s.Redis != nil {
		if err := s.Redis.Close(); err != nil {
			errs = append(errs, fmt.Errorf("failed to close Redis client: %w", err))
		}
	}

	if s.DB != nil {
		if err := s.DB.Close(); err != nil {
			errs = append(errs, fmt.Errorf("failed to close database connection: %w", err))
		}
	}

	return errors.Join(errs...)
}
