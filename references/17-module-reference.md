# Module Reference

## Table of Contents
- [Overview](#overview)
- [Core Modules](#core-modules)
- [Infrastructure Modules](#infrastructure-modules)
- [Library Modules](#library-modules)
- [Utility Modules](#utility-modules)
- [Third-Party Dependencies](#third-party-dependencies)

## Overview

This document provides a complete reference of all modules and packages in the Go boilerplate, including their purpose, key types, and main functions.

## Core Modules

### `cmd/go-boilerplate`

**Purpose**: Application entry point

**Key Files**:
- `main.go` - Application bootstrap and initialization

**Main Function**:
```go
func main()
```

**Responsibilities**:
- Load configuration
- Initialize dependencies
- Start server
- Handle graceful shutdown

---

### `internal/server`

**Purpose**: Server initialization and lifecycle management

**Key Types**:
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

**Main Functions**:
```go
func New(cfg *config.Config, logger *zerolog.Logger, loggerService *loggerPkg.LoggerService) (*Server, error)
func (s *Server) SetupHTTPServer(handler http.Handler)
func (s *Server) Start() error
func (s *Server) Shutdown(ctx context.Context) error
```

**Dependencies**:
- `internal/config`
- `internal/database`
- `internal/logger`
- `internal/lib/job`

---

### `internal/config`

**Purpose**: Configuration management

**Key Types**:
```go
type Config struct {
    Primary       Primary
    Server        ServerConfig
    Database      DatabaseConfig
    Auth          AuthConfig
    Redis         RedisConfig
    Integration   IntegrationConfig
    Observability *ObservabilityConfig
}
```

**Main Functions**:
```go
func LoadConfig() (*Config, error)
```

**Dependencies**:
- `github.com/knadh/koanf/v2`
- `github.com/go-playground/validator/v10`

---

### `internal/router`

**Purpose**: HTTP routing configuration

**Key Files**:
- `router.go` - Main router setup
- `system.go` - System routes (health, OpenAPI)

**Main Functions**:
```go
func NewRouter(s *server.Server, h *handler.Handlers, services *service.Services) *echo.Echo
func registerSystemRoutes(router *echo.Echo, h *handler.Handlers)
```

**Dependencies**:
- `github.com/labstack/echo/v4`
- `internal/handler`
- `internal/middleware`
- `internal/service`

---

### `internal/handler`

**Purpose**: HTTP request/response handling

**Key Types**:
```go
type Handlers struct {
    Health  *HealthHandler
    OpenAPI *OpenAPIHandler
}

type HealthHandler struct {
    server *server.Server
}

type OpenAPIHandler struct {
    server *server.Server
}
```

**Main Functions**:
```go
func NewHandlers(s *server.Server, services *service.Services) *Handlers
func (h *HealthHandler) Check(c echo.Context) error
func (h *OpenAPIHandler) Spec(c echo.Context) error
```

**Dependencies**:
- `github.com/labstack/echo/v4`
- `internal/server`
- `internal/service`

---

### `internal/service`

**Purpose**: Business logic implementation

**Key Types**:
```go
type Services struct {
    Auth *AuthService
    Job  *job.JobService
}

type AuthService struct {
    server *server.Server
}
```

**Main Functions**:
```go
func NewServices(s *server.Server, repos *repository.Repositories) (*Services, error)
```

**Dependencies**:
- `internal/server`
- `internal/repository`
- `internal/lib/job`

---

### `internal/repository`

**Purpose**: Data access layer

**Key Types**:
```go
type Repositories struct {
    // Add repositories here
}
```

**Main Functions**:
```go
func NewRepositories(s *server.Server) *Repositories
```

**Dependencies**:
- `internal/server`

---

### `internal/model`

**Purpose**: Domain entities

**Key Types**:
```go
type BaseModel struct {
    ID        string    `json:"id" db:"id"`
    CreatedAt time.Time `json:"created_at" db:"created_at"`
    UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}
```

**Dependencies**: None (pure domain models)

## Infrastructure Modules

### `internal/database`

**Purpose**: Database connection and migrations

**Key Types**:
```go
type Database struct {
    Pool *pgxpool.Pool
    log  *zerolog.Logger
}
```

**Main Functions**:
```go
func New(cfg *config.Config, logger *zerolog.Logger, loggerService *loggerConfig.LoggerService) (*Database, error)
func (db *Database) Close() error
func Migrate(ctx context.Context, logger *zerolog.Logger, cfg *config.Config) error
```

**Dependencies**:
- `github.com/jackc/pgx/v5`
- `github.com/jackc/pgx/v5/pgxpool`
- `github.com/jackc/tern/v2`
- `github.com/newrelic/go-agent/v3/integrations/nrpgx5`

---

### `internal/logger`

**Purpose**: Logging infrastructure

**Key Types**:
```go
type LoggerService struct {
    app *newrelic.Application
}
```

**Main Functions**:
```go
func NewLoggerService(cfg *config.ObservabilityConfig) *LoggerService
func NewLoggerWithService(cfg *config.ObservabilityConfig, service *LoggerService) *zerolog.Logger
func (ls *LoggerService) GetApplication() *newrelic.Application
func (ls *LoggerService) Shutdown()
```

**Dependencies**:
- `github.com/rs/zerolog`
- `github.com/newrelic/go-agent/v3`

---

### `internal/middleware`

**Purpose**: HTTP middleware

**Key Types**:
```go
type Middlewares struct {
    Global          *GlobalMiddlewares
    Auth            *AuthMiddleware
    ContextEnhancer *ContextEnhancer
    Tracing         *TracingMiddleware
    RateLimit       *RateLimitMiddleware
}
```

**Main Functions**:
```go
func NewMiddlewares(s *server.Server) *Middlewares
func (global *GlobalMiddlewares) CORS() echo.MiddlewareFunc
func (global *GlobalMiddlewares) Secure() echo.MiddlewareFunc
func (global *GlobalMiddlewares) RequestLogger() echo.MiddlewareFunc
func (global *GlobalMiddlewares) Recover() echo.MiddlewareFunc
func (global *GlobalMiddlewares) GlobalErrorHandler(err error, c echo.Context)
func (auth *AuthMiddleware) RequireAuth(next echo.HandlerFunc) echo.HandlerFunc
func RequestID() echo.MiddlewareFunc
```

**Dependencies**:
- `github.com/labstack/echo/v4`
- `github.com/clerk/clerk-sdk-go/v2`
- `github.com/newrelic/go-agent/v3`

## Library Modules

### `internal/lib/job`

**Purpose**: Background job processing

**Key Types**:
```go
type JobService struct {
    Client *asynq.Client
    server *asynq.Server
    logger *zerolog.Logger
}
```

**Main Functions**:
```go
func NewJobService(logger *zerolog.Logger, cfg *config.Config) *JobService
func (j *JobService) InitHandlers(cfg *config.Config, logger *zerolog.Logger)
func (j *JobService) Start() error
func (j *JobService) Stop()
func (j *JobService) handleWelcomeEmailTask(ctx context.Context, t *asynq.Task) error
```

**Task Types**:
```go
const (
    TaskWelcome = "email:welcome"
)
```

**Dependencies**:
- `github.com/hibiken/asynq`
- `internal/lib/email`

---

### `internal/lib/email`

**Purpose**: Email service

**Key Types**:
```go
type Client struct {
    client *resend.Client
    logger *zerolog.Logger
}

type Template string

const (
    TemplateWelcome Template = "welcome"
)
```

**Main Functions**:
```go
func NewClient(cfg *config.Config, logger *zerolog.Logger) *Client
func (c *Client) SendEmail(to, subject string, templateName Template, data map[string]string) error
```

**Dependencies**:
- `github.com/resend/resend-go/v2`

---

### `internal/lib/utils`

**Purpose**: Utility functions

**Main Functions**:
```go
// Add utility functions here
```

**Dependencies**: Varies

## Utility Modules

### `internal/errs`

**Purpose**: Error handling

**Key Types**:
```go
type HTTPError struct {
    Code     string       `json:"code"`
    Message  string       `json:"message"`
    Status   int          `json:"status"`
    Override bool         `json:"override"`
    Errors   []FieldError `json:"errors,omitempty"`
    Action   *Action      `json:"action,omitempty"`
}

type FieldError struct {
    Field string `json:"field"`
    Error string `json:"error"`
}

type Action struct {
    Type    ActionType `json:"type"`
    Message string     `json:"message"`
    Value   string     `json:"value"`
}
```

**Main Functions**:
```go
func NewUnauthorizedError(message string, override bool) *HTTPError
func NewForbiddenError(message string, override bool) *HTTPError
func NewBadRequestError(message string, override bool, code *string, errors []FieldError, action *Action) *HTTPError
func NewNotFoundError(message string, override bool, code *string) *HTTPError
func NewInternalServerError() *HTTPError
func ValidationError(err error) *HTTPError
func MakeUpperCaseWithUnderscores(str string) string
```

**Dependencies**: None

---

### `internal/sqlerr`

**Purpose**: SQL error handling

**Main Functions**:
```go
func HandleError(err error) error
```

**Dependencies**:
- `github.com/jackc/pgx/v5`
- `internal/errs`

---

### `internal/validation`

**Purpose**: Input validation utilities

**Main Functions**:
```go
// Add validation utilities here
```

**Dependencies**:
- `github.com/go-playground/validator/v10`

---

### `internal/testing`

**Purpose**: Testing infrastructure

**Key Types**:
```go
type TestDB struct {
    Pool   *pgxpool.Pool
    Config *config.Config
}
```

**Main Functions**:
```go
func SetupTestDB(t *testing.T) *TestDB
func (db *TestDB) Cleanup()
func CreateTestServer(logger *zerolog.Logger, db *TestDB) *server.Server
func RunInTransaction(t *testing.T, db *TestDB, fn func(tx pgx.Tx))
```

**Dependencies**:
- `github.com/testcontainers/testcontainers-go`
- `github.com/stretchr/testify`

## Third-Party Dependencies

### Web Framework

**Echo v4** (`github.com/labstack/echo/v4`)
- High-performance HTTP framework
- Middleware support
- Request binding and validation

---

### Database

**pgx v5** (`github.com/jackc/pgx/v5`)
- PostgreSQL driver
- Connection pooling
- High performance

**tern** (`github.com/jackc/tern/v2`)
- Database migrations
- Version control for schema

---

### Authentication

**Clerk SDK** (`github.com/clerk/clerk-sdk-go/v2`)
- User authentication
- JWT validation
- Organization management

---

### Background Jobs

**Asynq** (`github.com/hibiken/asynq`)
- Redis-based job queue
- Automatic retries
- Priority queues
- Scheduled tasks

---

### Email

**Resend** (`github.com/resend/resend-go/v2`)
- Transactional emails
- HTML templates
- Delivery tracking

---

### Observability

**New Relic** (`github.com/newrelic/go-agent/v3`)
- APM monitoring
- Distributed tracing
- Performance insights
- Error tracking

**Zerolog** (`github.com/rs/zerolog`)
- Structured logging
- High performance
- JSON output

---

### Configuration

**Koanf** (`github.com/knadh/koanf/v2`)
- Configuration management
- Environment variables
- Type-safe config

---

### Validation

**validator** (`github.com/go-playground/validator/v10`)
- Struct validation
- Custom validators
- Field-level validation

---

### Testing

**Testcontainers** (`github.com/testcontainers/testcontainers-go`)
- Docker containers for tests
- Real database testing
- Isolated test environments

**Testify** (`github.com/stretchr/testify`)
- Assertions
- Mocking
- Test suites

---

### Utilities

**UUID** (`github.com/google/uuid`)
- UUID generation
- Request ID generation

**Redis** (`github.com/redis/go-redis/v9`)
- Redis client
- Connection pooling
- Pub/sub support

**Errors** (`github.com/pkg/errors`)
- Error wrapping
- Stack traces
- Error handling

## Module Dependency Graph

```
main.go
  ↓
server
  ├── config
  ├── database
  │   └── migrations
  ├── logger
  └── lib/job
      └── lib/email
  ↓
repository
  └── server
  ↓
service
  ├── server
  └── repository
  ↓
handler
  ├── server
  └── service
  ↓
router
  ├── handler
  ├── middleware
  └── service
```

## Summary

This boilerplate includes:

**Core Modules**: 8 modules (cmd, server, config, router, handler, service, repository, model)

**Infrastructure Modules**: 3 modules (database, logger, middleware)

**Library Modules**: 3 modules (job, email, utils)

**Utility Modules**: 4 modules (errs, sqlerr, validation, testing)

**Third-Party Dependencies**: 15+ carefully selected libraries

All modules follow clean architecture principles with clear separation of concerns and explicit dependencies.
