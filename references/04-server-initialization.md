# Server Initialization

## Table of Contents
- [Overview](#overview)
- [Server Struct](#server-struct)
- [Initialization Sequence](#initialization-sequence)
- [Startup Process](#startup-process)
- [Graceful Shutdown](#graceful-shutdown)
- [Why This Design?](#why-this-design)

## Overview

The `Server` struct is the **heart of the application**, acting as a dependency container that holds all infrastructure components. It's initialized in a specific order to ensure all dependencies are available when needed.

## Server Struct

```go
// internal/server/server.go
type Server struct {
    Config        *config.Config
    Logger        *zerolog.Logger
    LoggerService *loggerPkg.LoggerService
    DB            *database.Database
    Redis         *redis.Client
    httpServer    *http.Server
    Job           *job.JobService
}
```

### Field Breakdown

| Field | Type | Purpose |
|-------|------|---------|
| `Config` | `*config.Config` | Application configuration |
| `Logger` | `*zerolog.Logger` | Structured logger |
| `LoggerService` | `*LoggerService` | New Relic integration |
| `DB` | `*database.Database` | PostgreSQL connection pool |
| `Redis` | `*redis.Client` | Redis client |
| `httpServer` | `*http.Server` | HTTP server (private) |
| `Job` | `*job.JobService` | Background job service |

### Why This Design?

**Dependency Container Pattern**:
- Single source of truth for infrastructure
- Easy to pass to all layers
- Simplifies testing (create test server)
- Clear lifecycle management

**Explicit Dependencies**:
- No hidden global state
- All dependencies visible
- Easy to mock for testing

## Initialization Sequence

### Complete Flow (main.go)

```go
func main() {
    // 1. Load Configuration
    cfg, err := config.LoadConfig()
    if err != nil {
        panic("failed to load config: " + err.Error())
    }
    
    // 2. Initialize Observability
    loggerService := logger.NewLoggerService(cfg.Observability)
    defer loggerService.Shutdown()
    
    log := logger.NewLoggerWithService(cfg.Observability, loggerService)
    
    // 3. Run Migrations (non-local environments)
    if cfg.Primary.Env != "local" {
        if err := database.Migrate(context.Background(), &log, cfg); err != nil {
            log.Fatal().Err(err).Msg("failed to migrate database")
        }
    }
    
    // 4. Initialize Server
    srv, err := server.New(cfg, &log, loggerService)
    if err != nil {
        log.Fatal().Err(err).Msg("failed to initialize server")
    }
    
    // 5. Initialize Layers
    repos := repository.NewRepositories(srv)
    services, err := service.NewServices(srv, repos)
    if err != nil {
        log.Fatal().Err(err).Msg("could not create services")
    }
    handlers := handler.NewHandlers(srv, services)
    
    // 6. Setup Router
    r := router.NewRouter(srv, handlers, services)
    
    // 7. Configure HTTP Server
    srv.SetupHTTPServer(r)
    
    // 8. Setup Graceful Shutdown
    ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
    
    // 9. Start Server
    go func() {
        if err = srv.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
            log.Fatal().Err(err).Msg("failed to start server")
        }
    }()
    
    // 10. Wait for Interrupt
    <-ctx.Done()
    
    // 11. Graceful Shutdown
    ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
    if err = srv.Shutdown(ctx); err != nil {
        log.Fatal().Err(err).Msg("server forced to shutdown")
    }
    stop()
    cancel()
    
    log.Info().Msg("server exited properly")
}
```

### Why This Order?

```
Configuration → Observability → Migrations → Server → Layers → Router → Start
```

1. **Configuration First**: Everything depends on config
2. **Observability Second**: Need logging for everything else
3. **Migrations Third**: Database must be ready before server
4. **Server Fourth**: Infrastructure before business logic
5. **Layers Fifth**: Data → Business → Presentation
6. **Router Sixth**: Wire everything together
7. **Start Last**: Begin serving requests

## Startup Process

### Step 1: Configuration Loading

```go
cfg, err := config.LoadConfig()
```

**What happens**:
- Loads environment variables
- Validates configuration
- Sets defaults
- Fails fast on errors

**Why first?**
- Everything depends on configuration
- Fail early if config is wrong
- No point starting without valid config

---

### Step 2: Observability Setup

```go
loggerService := logger.NewLoggerService(cfg.Observability)
log := logger.NewLoggerWithService(cfg.Observability, loggerService)
```

**What happens**:
- Initializes New Relic APM
- Creates structured logger
- Configures log level and format
- Sets up log forwarding

**Why second?**
- Need logging for everything else
- Observability from the start
- Catch initialization errors

---

### Step 3: Database Migrations

```go
if cfg.Primary.Env != "local" {
    database.Migrate(context.Background(), &log, cfg)
}
```

**What happens**:
- Connects to database
- Runs pending migrations
- Updates schema version

**Why skip in local?**
- Developers run migrations manually
- Faster iteration
- More control

**Why run in production?**
- Automated deployment
- Consistent schema
- No manual steps

---

### Step 4: Server Initialization

```go
srv, err := server.New(cfg, &log, loggerService)
```

**What happens inside `server.New()`**:

```go
func New(cfg *config.Config, logger *zerolog.Logger, loggerService *loggerPkg.LoggerService) (*Server, error) {
    // 1. Initialize Database
    db, err := database.New(cfg, logger, loggerService)
    if err != nil {
        return nil, fmt.Errorf("failed to initialize database: %w", err)
    }
    
    // 2. Initialize Redis
    redisClient := redis.NewClient(&redis.Options{
        Addr: cfg.Redis.Address,
    })
    
    // Add New Relic hooks
    if loggerService != nil && loggerService.GetApplication() != nil {
        redisClient.AddHook(nrredis.NewHook(redisClient.Options()))
    }
    
    // Test connection
    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()
    
    if err := redisClient.Ping(ctx).Err(); err != nil {
        logger.Error().Err(err).Msg("Failed to connect to Redis")
        // Don't fail startup if Redis is unavailable
    }
    
    // 3. Initialize Job Service
    jobService := job.NewJobService(logger, cfg)
    jobService.InitHandlers(cfg, logger)
    
    // Start job server
    if err := jobService.Start(); err != nil {
        return nil, err
    }
    
    // 4. Create Server
    return &Server{
        Config:        cfg,
        Logger:        logger,
        LoggerService: loggerService,
        DB:            db,
        Redis:         redisClient,
        Job:           jobService,
    }, nil
}
```

**Why this order?**
- Database first (most critical)
- Redis second (less critical, can fail)
- Jobs third (depends on Redis)

---

### Step 5: Layer Initialization

```go
repos := repository.NewRepositories(srv)
services := service.NewServices(srv, repos)
handlers := handler.NewHandlers(srv, services)
```

**Dependency Flow**:
```
Server → Repositories → Services → Handlers
```

**Why this order?**
- Repositories depend on Server (for DB)
- Services depend on Repositories (for data access)
- Handlers depend on Services (for business logic)

---

### Step 6: Router Setup

```go
r := router.NewRouter(srv, handlers, services)
```

**What happens**:
- Creates Echo instance
- Registers middleware
- Registers routes
- Sets error handler

---

### Step 7: HTTP Server Configuration

```go
srv.SetupHTTPServer(r)
```

```go
func (s *Server) SetupHTTPServer(handler http.Handler) {
    s.httpServer = &http.Server{
        Addr:         ":" + s.Config.Server.Port,
        Handler:      handler,
        ReadTimeout:  time.Duration(s.Config.Server.ReadTimeout) * time.Second,
        WriteTimeout: time.Duration(s.Config.Server.WriteTimeout) * time.Second,
        IdleTimeout:  time.Duration(s.Config.Server.IdleTimeout) * time.Second,
    }
}
```

**Timeout Configuration**:
- **ReadTimeout**: Max time to read request (prevents slow clients)
- **WriteTimeout**: Max time to write response (prevents slow handlers)
- **IdleTimeout**: Max time for keep-alive connections

---

### Step 8: Graceful Shutdown Setup

```go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
```

**What this does**:
- Listens for interrupt signals (Ctrl+C, SIGTERM)
- Creates cancellable context
- Allows graceful shutdown

---

### Step 9: Start Server

```go
go func() {
    if err = srv.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
        log.Fatal().Err(err).Msg("failed to start server")
    }
}()
```

**Why in goroutine?**
- `ListenAndServe()` blocks
- Need to listen for shutdown signal
- Allows concurrent execution

```go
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
```

---

### Step 10: Wait for Shutdown Signal

```go
<-ctx.Done()
```

**Blocks until**:
- User presses Ctrl+C
- SIGTERM received (Kubernetes, Docker)
- SIGINT received

## Graceful Shutdown

### Shutdown Sequence

```go
// 1. Create shutdown context with timeout
ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
defer cancel()

// 2. Shutdown server
if err = srv.Shutdown(ctx); err != nil {
    log.Fatal().Err(err).Msg("server forced to shutdown")
}

// 3. Cleanup
stop()
cancel()

log.Info().Msg("server exited properly")
```

### Server Shutdown Implementation

```go
func (s *Server) Shutdown(ctx context.Context) error {
    // 1. Stop accepting new requests
    if err := s.httpServer.Shutdown(ctx); err != nil {
        return fmt.Errorf("failed to shutdown HTTP server: %w", err)
    }
    
    // 2. Close database connections
    if err := s.DB.Close(); err != nil {
        return fmt.Errorf("failed to close database connection: %w", err)
    }
    
    // 3. Stop background jobs
    if s.Job != nil {
        s.Job.Stop()
    }
    
    return nil
}
```

### Shutdown Steps

1. **Stop HTTP Server**:
   - Stop accepting new connections
   - Wait for in-flight requests to complete
   - Timeout after 30 seconds

2. **Close Database**:
   - Close all connections in pool
   - Wait for active queries to complete

3. **Stop Background Jobs**:
   - Stop accepting new jobs
   - Wait for running jobs to complete
   - Close Redis connections

### Why Graceful Shutdown?

✅ **No Data Loss**: Complete in-flight requests
✅ **Clean State**: Proper resource cleanup
✅ **Zero Downtime**: Works with rolling deployments
✅ **Container Friendly**: Kubernetes/Docker compatible

### Shutdown Timeout

```go
ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
```

**30 seconds allows**:
- Long-running requests to complete
- Database transactions to finish
- Background jobs to wrap up

**After 30 seconds**:
- Force shutdown
- Log error
- Exit anyway

## Why This Design?

### 1. Explicit Initialization Order

**Benefits**:
- No hidden dependencies
- Clear startup sequence
- Easy to debug initialization issues
- Compile-time dependency checking

### 2. Fail Fast

**Benefits**:
- Catch errors at startup
- Don't serve requests with broken infrastructure
- Clear error messages
- No partial initialization

### 3. Server as Dependency Container

**Benefits**:
- Single source of truth
- Easy to pass around
- Simplifies testing
- Clear lifecycle

### 4. Graceful Shutdown

**Benefits**:
- No data loss
- Clean resource cleanup
- Production-ready
- Container-friendly

### 5. Separation of Concerns

**Benefits**:
- HTTP server separate from business logic
- Infrastructure separate from application
- Easy to test each layer
- Clear responsibilities

## Testing

### Creating Test Server

```go
func CreateTestServer(logger *zerolog.Logger, db *TestDB) *server.Server {
    return &server.Server{
        Logger: logger,
        DB: &database.Database{
            Pool: db.Pool,
        },
        Config: db.Config,
    }
}
```

**Why separate function?**
- Simplified server for tests
- No Redis/Jobs needed
- Faster test execution
- Isolated test environment

## Summary

The server initialization provides:

✅ **Clear startup sequence** - Explicit order
✅ **Fail fast** - Catch errors early
✅ **Graceful shutdown** - Clean resource cleanup
✅ **Dependency injection** - Explicit dependencies
✅ **Testability** - Easy to create test servers
✅ **Production-ready** - Timeouts, error handling, observability

**Key Takeaways**:
1. Server is a dependency container
2. Initialization order matters
3. Fail fast on errors
4. Graceful shutdown is critical
5. Clear separation of concerns
