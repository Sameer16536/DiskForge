# Architecture Overview

## Table of Contents
- [Introduction](#introduction)
- [Architectural Pattern](#architectural-pattern)
- [Core Design Principles](#core-design-principles)
- [Application Flow](#application-flow)
- [Layer Responsibilities](#layer-responsibilities)
- [Dependency Flow](#dependency-flow)
- [Key Architectural Decisions](#key-architectural-decisions)

## Introduction

This Go boilerplate implements a **Clean Architecture** pattern with clear separation of concerns, making it maintainable, testable, and scalable. The architecture is designed for production use with built-in observability, error handling, and graceful degradation.

### High-Level Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                        HTTP Clients                          │
└────────────────────────┬────────────────────────────────────┘
                         │
┌────────────────────────▼────────────────────────────────────┐
│                    Middleware Layer                          │
│  • Rate Limiting  • CORS  • Auth  • Tracing  • Logging      │
└────────────────────────┬────────────────────────────────────┘
                         │
┌────────────────────────▼────────────────────────────────────┐
│                     Router Layer                             │
│              Maps HTTP routes to handlers                    │
└────────────────────────┬────────────────────────────────────┘
                         │
┌────────────────────────▼────────────────────────────────────┐
│                    Handler Layer                             │
│         HTTP request/response handling & validation          │
└────────────────────────┬────────────────────────────────────┘
                         │
┌────────────────────────▼────────────────────────────────────┐
│                    Service Layer                             │
│              Business logic implementation                   │
└────────────────────────┬────────────────────────────────────┘
                         │
┌────────────────────────▼────────────────────────────────────┐
│                  Repository Layer                            │
│                 Data access logic                            │
└────────────────────────┬────────────────────────────────────┘
                         │
┌────────────────────────▼────────────────────────────────────┐
│                   Database (PostgreSQL)                      │
└─────────────────────────────────────────────────────────────┘
```

## Architectural Pattern

### Clean Architecture Layers

This boilerplate follows **Clean Architecture** (also known as Hexagonal Architecture or Ports and Adapters):

1. **Entities/Models** (`internal/model`): Core business entities
2. **Use Cases/Services** (`internal/service`): Business logic
3. **Interface Adapters** (`internal/handler`, `internal/repository`): Adapt external interfaces
4. **Frameworks & Drivers** (`internal/router`, `internal/middleware`, `internal/database`): External tools

### Why Clean Architecture?

**Testability**: Each layer can be tested independently with mocks
- Handlers can be tested without a real database
- Services can be tested without HTTP infrastructure
- Repositories can be tested with test containers

**Maintainability**: Clear boundaries make it easy to locate and modify code
- Need to change database? Only touch the repository layer
- Need to change API response format? Only touch handlers
- Need to add business logic? Only touch services

**Flexibility**: Easy to swap implementations
- Switch from PostgreSQL to MySQL? Change repository implementation
- Switch from Echo to Gin? Change router/handler layer
- Add GraphQL alongside REST? Add new handlers using same services

## Core Design Principles

### 1. Dependency Injection

All dependencies are explicitly injected, never created internally:

```go
// ❌ BAD: Creating dependencies internally
func NewUserService() *UserService {
    db := database.Connect() // Hidden dependency!
    return &UserService{db: db}
}

// ✅ GOOD: Explicit dependency injection
func NewUserService(server *server.Server, repos *repository.Repositories) *UserService {
    return &UserService{
        server: server,
        repos:  repos,
    }
}
```

**Why?**
- Makes dependencies visible and explicit
- Enables easy testing with mocks
- Prevents hidden global state
- Makes initialization order clear

### 2. Server as Dependency Container

The `Server` struct acts as a dependency container holding all infrastructure:

```go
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

**Why?**
- Single source of truth for infrastructure
- Easy to pass around entire context
- Simplifies testing (create test server with test dependencies)
- Clear lifecycle management

### 3. Layered Initialization

Dependencies are initialized in a specific order in `main.go`:

```go
// 1. Configuration
cfg := config.LoadConfig()

// 2. Observability (logging, tracing)
loggerService := logger.NewLoggerService(cfg.Observability)
log := logger.NewLoggerWithService(cfg.Observability, loggerService)

// 3. Infrastructure (database, Redis, jobs)
srv := server.New(cfg, &log, loggerService)

// 4. Data layer
repos := repository.NewRepositories(srv)

// 5. Business logic
services := service.NewServices(srv, repos)

// 6. Presentation layer
handlers := handler.NewHandlers(srv, services)

// 7. Routing
router := router.NewRouter(srv, handlers, services)
```

**Why?**
- Makes dependencies explicit
- Prevents circular dependencies
- Easy to understand initialization flow
- Compile-time dependency checking

### 4. Error Handling Strategy

Structured error handling with custom error types:

```go
// Custom HTTP errors with metadata
type HTTPError struct {
    Code     string       `json:"code"`
    Message  string       `json:"message"`
    Status   int          `json:"status"`
    Override bool         `json:"override"`
    Errors   []FieldError `json:"errors"`
    Action   *Action      `json:"action"`
}
```

**Why?**
- Consistent error responses across the API
- Client-friendly error messages
- Detailed logging for debugging
- Ability to include field-level validation errors

### 5. Context Enhancement

Request context is enhanced at middleware level:

```go
// Middleware adds to context
c.Set("request_id", uuid.New().String())
c.Set("user_id", claims.Subject)
c.Set("logger", enhancedLogger)

// Handlers/services retrieve from context
requestID := middleware.GetRequestID(c)
logger := middleware.GetLogger(c)
```

**Why?**
- Request-scoped data available everywhere
- Automatic correlation in logs
- Distributed tracing support
- No need to pass logger/IDs explicitly

## Application Flow

### Request Lifecycle

```
1. HTTP Request arrives
   ↓
2. Rate Limiting Middleware (global)
   ↓
3. CORS Middleware (global)
   ↓
4. Security Headers Middleware (global)
   ↓
5. Request ID Middleware (assigns unique ID)
   ↓
6. New Relic Tracing Middleware (starts transaction)
   ↓
7. Tracing Enhancement Middleware (adds trace context)
   ↓
8. Context Enhancement Middleware (adds logger, request metadata)
   ↓
9. Request Logger Middleware (logs request details)
   ↓
10. Recover Middleware (panic recovery)
    ↓
11. Router matches route
    ↓
12. Route-specific middleware (e.g., Auth)
    ↓
13. Handler receives request
    ↓
14. Handler validates input
    ↓
15. Handler calls Service
    ↓
16. Service executes business logic
    ↓
17. Service calls Repository (if needed)
    ↓
18. Repository queries Database
    ↓
19. Results bubble back up
    ↓
20. Handler formats response
    ↓
21. Response sent to client
    ↓
22. Request Logger logs response
```

### Startup Sequence

```go
// main.go startup flow
func main() {
    // 1. Load configuration from environment
    cfg := config.LoadConfig()
    
    // 2. Initialize observability (New Relic + Zerolog)
    loggerService := logger.NewLoggerService(cfg.Observability)
    log := logger.NewLoggerWithService(cfg.Observability, loggerService)
    
    // 3. Run database migrations (non-local environments)
    if cfg.Primary.Env != "local" {
        database.Migrate(context.Background(), &log, cfg)
    }
    
    // 4. Initialize server (DB, Redis, Jobs)
    srv := server.New(cfg, &log, loggerService)
    
    // 5. Initialize layers (repos → services → handlers)
    repos := repository.NewRepositories(srv)
    services := service.NewServices(srv, repos)
    handlers := handler.NewHandlers(srv, services)
    
    // 6. Setup routing
    router := router.NewRouter(srv, handlers, services)
    
    // 7. Configure HTTP server
    srv.SetupHTTPServer(router)
    
    // 8. Start server in goroutine
    go srv.Start()
    
    // 9. Wait for interrupt signal
    <-ctx.Done()
    
    // 10. Graceful shutdown
    srv.Shutdown(ctx)
}
```

### Graceful Shutdown

```go
// Wait for interrupt signal
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
<-ctx.Done()

// Shutdown with timeout
ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
defer cancel()

// Shutdown sequence:
// 1. Stop accepting new requests
// 2. Wait for in-flight requests to complete
// 3. Close database connections
// 4. Stop background job workers
srv.Shutdown(ctx)
```

**Why?**
- Prevents data loss
- Completes in-flight requests
- Clean resource cleanup
- Kubernetes/container friendly

## Layer Responsibilities

### Handler Layer (`internal/handler`)

**Responsibilities:**
- HTTP request/response handling
- Input validation
- Request parsing (JSON, query params, path params)
- Response formatting
- HTTP status codes
- Calling appropriate services

**Does NOT:**
- Contain business logic
- Access database directly
- Manage transactions

**Example:**
```go
func (h *HealthHandler) Check(c echo.Context) error {
    // 1. Parse request (if needed)
    // 2. Validate input
    // 3. Call service
    status := h.service.CheckHealth()
    // 4. Format response
    return c.JSON(http.StatusOK, status)
}
```

### Service Layer (`internal/service`)

**Responsibilities:**
- Business logic implementation
- Orchestrating multiple repositories
- Transaction management
- Business rule validation
- Calling external services (email, jobs)

**Does NOT:**
- Know about HTTP (no echo.Context)
- Format HTTP responses
- Parse HTTP requests

**Example:**
```go
func (s *AuthService) ValidateToken(token string) (*User, error) {
    // Business logic here
    // May call multiple repositories
    // May trigger background jobs
    return user, nil
}
```

### Repository Layer (`internal/repository`)

**Responsibilities:**
- Database queries
- Data mapping (DB ↔ Models)
- Query construction
- Connection management

**Does NOT:**
- Contain business logic
- Know about HTTP
- Make business decisions

**Example:**
```go
func (r *UserRepository) FindByID(ctx context.Context, id string) (*model.User, error) {
    // Pure data access
    var user model.User
    err := r.db.Pool.QueryRow(ctx, "SELECT * FROM users WHERE id = $1", id).Scan(&user)
    return &user, err
}
```

## Dependency Flow

### Dependency Direction

```
Handler → Service → Repository → Database
   ↓         ↓          ↓
Server ← Server ← Server
```

**Rules:**
1. Outer layers depend on inner layers
2. Inner layers never depend on outer layers
3. All layers can depend on `Server` (dependency container)
4. All layers can depend on `Model` (domain entities)

### Why This Direction?

- **Testability**: Inner layers can be tested without outer layers
- **Flexibility**: Outer layers can be replaced without changing inner layers
- **Business Logic Protection**: Core business logic is isolated from infrastructure

## Key Architectural Decisions

### 1. Why Echo Framework?

**Chosen**: Echo v4

**Reasons:**
- High performance (one of the fastest Go frameworks)
- Minimal overhead
- Excellent middleware support
- Great documentation
- Active community
- Built-in features (validation, binding, rendering)

**Alternatives Considered:**
- Gin: Similar performance, but Echo has better middleware ecosystem
- Chi: More minimal, but Echo provides more out-of-the-box
- Fiber: Fast but uses Fasthttp (not net/http standard)

### 2. Why pgx Instead of database/sql?

**Chosen**: pgx/v5

**Reasons:**
- PostgreSQL-specific optimizations
- Better performance than database/sql
- Native support for PostgreSQL types
- Connection pooling built-in
- Excellent error handling
- Prepared statement support

**Trade-off**: Tied to PostgreSQL (acceptable for this use case)

### 3. Why Asynq for Background Jobs?

**Chosen**: Asynq (Redis-based)

**Reasons:**
- Simple API
- Reliable (Redis persistence)
- Automatic retries
- Priority queues
- Scheduled tasks
- Web UI for monitoring
- Low latency

**Alternatives Considered:**
- Machinery: More complex setup
- Gocraft/work: Less active maintenance
- RabbitMQ: Overkill for most use cases

### 4. Why Clerk for Authentication?

**Chosen**: Clerk SDK

**Reasons:**
- Production-ready auth out of the box
- Handles complex auth flows
- Multi-tenancy support
- Organization/team management
- Excellent developer experience
- Reduces security burden

**Trade-off**: External dependency, but auth is complex and Clerk handles it well

### 5. Why New Relic for Observability?

**Chosen**: New Relic APM + Zerolog

**Reasons:**
- Comprehensive APM features
- Distributed tracing
- Database query monitoring
- Error tracking
- Performance insights
- Log correlation

**Alternatives Considered:**
- OpenTelemetry: More flexible but requires more setup
- Datadog: Similar features, pricing considerations
- Prometheus + Grafana: More setup, self-hosted

### 6. Why Testcontainers?

**Chosen**: Testcontainers for integration tests

**Reasons:**
- Real database in tests (not mocks)
- Isolated test environments
- Reproducible tests
- Tests actual SQL queries
- Catches integration issues early

**Trade-off**: Slower tests, but higher confidence

## Patterns Used

### 1. Constructor Pattern

Every struct has a `New*` constructor:

```go
func NewUserService(server *server.Server, repos *repository.Repositories) *UserService {
    return &UserService{
        server: server,
        repos:  repos,
    }
}
```

### 2. Aggregator Pattern

`Handlers`, `Services`, `Repositories` are aggregators:

```go
type Handlers struct {
    Health  *HealthHandler
    OpenAPI *OpenAPIHandler
    // More handlers...
}
```

**Why?**
- Single point to access all handlers/services/repos
- Easy to add new ones
- Clear structure

### 3. Middleware Chain Pattern

Middleware is composed in a chain:

```go
router.Use(
    middlewares.Global.CORS(),
    middlewares.Global.Secure(),
    middleware.RequestID(),
    middlewares.Tracing.NewRelicMiddleware(),
    // ...
)
```

### 4. Context Enhancement Pattern

Middleware enhances context for downstream handlers:

```go
// Middleware adds data
c.Set("request_id", id)

// Handler retrieves data
requestID := middleware.GetRequestID(c)
```

## Summary

This architecture provides:

✅ **Clear separation of concerns** - Each layer has a single responsibility
✅ **Testability** - Easy to test each layer independently
✅ **Maintainability** - Easy to locate and modify code
✅ **Scalability** - Designed for production use
✅ **Observability** - Built-in logging, tracing, and monitoring
✅ **Type Safety** - Leverages Go's type system
✅ **Production-Ready** - Error handling, graceful shutdown, connection pooling

The architecture is opinionated but flexible, providing a solid foundation for building scalable backend services.
