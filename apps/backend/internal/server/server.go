package server

import (
	"context"
	"errors"
	"fmt"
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
			logger.Error().Err(err).Msg("Failed to connect to Redis, continuing without Redis")
		} else {
			jobService = job.NewJobService(logger, cfg)
			jobService.InitHandlers(cfg, logger)
			if err := jobService.Start(); err != nil {
				return nil, err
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
	s.httpServer = &http.Server{
		Addr:         ":" + s.Config.Server.Port,
		Handler:      handler,
		ReadTimeout:  time.Duration(s.Config.Server.ReadTimeout) * time.Second,
		WriteTimeout: time.Duration(s.Config.Server.WriteTimeout) * time.Second,
		IdleTimeout:  time.Duration(s.Config.Server.IdleTimeout) * time.Second,
	}
}

func (s *Server) Start() error {
	if s.httpServer == nil {
		return errors.New("HTTP server not initialized")
	}

	s.Logger.Info().
		Str("port", s.Config.Server.Port).
		Str("env", s.Config.Primary.Env).
		Msg("starting server")

	return s.httpServer.ListenAndServe()
}

// Shutdown gracefully stops the HTTP server, database pool (if initialized), and job worker.
func (s *Server) Shutdown(ctx context.Context) error {
	if s.httpServer != nil {
		if err := s.httpServer.Shutdown(ctx); err != nil {
			return fmt.Errorf("failed to shutdown HTTP server: %w", err)
		}
	}

	if s.DB != nil {
		if err := s.DB.Close(); err != nil {
			return fmt.Errorf("failed to close database connection: %w", err)
		}
	}

	if s.Job != nil {
		s.Job.Stop()
	}

	return nil
}
