# Folder Structure

## Table of Contents
- [Overview](#overview)
- [Root Directory](#root-directory)
- [Backend Application Structure](#backend-application-structure)
- [Internal Package Organization](#internal-package-organization)
- [Why This Structure?](#why-this-structure)

## Overview

This project uses a **monorepo structure** managed by Turborepo, containing both backend (Go) and frontend packages. The backend follows Go's standard project layout with an emphasis on the `internal` directory for application-specific code.

## Root Directory

```
go-boilerplate/
├── apps/                    # Application code
│   ├── backend/            # Go backend application
│   └── frontend/           # Frontend applications (if any)
├── packages/               # Shared packages
├── references/             # 📚 Documentation (this folder)
├── .gitignore
├── LICENSE
├── README.md
├── bun.lock
├── package.json            # Monorepo package configuration
└── turbo.json             # Turborepo configuration
```

### Why Monorepo?

**Advantages:**
- **Code Sharing**: Share types, utilities between frontend and backend
- **Atomic Changes**: Change API and frontend in single commit
- **Simplified Dependency Management**: Single version of truth
- **Better Developer Experience**: Single repo to clone and work with

**Turborepo Benefits:**
- Intelligent caching of builds
- Parallel task execution
- Remote caching support
- Incremental builds

## Backend Application Structure

```
apps/backend/
├── cmd/                           # Application entry points
│   └── go-boilerplate/
│       └── main.go               # Main application entry point
├── internal/                      # Private application code
│   ├── config/                   # Configuration management
│   ├── database/                 # Database layer
│   ├── errs/                     # Error handling
│   ├── handler/                  # HTTP handlers
│   ├── lib/                      # Internal libraries
│   ├── logger/                   # Logging infrastructure
│   ├── middleware/               # HTTP middleware
│   ├── model/                    # Domain models
│   ├── repository/               # Data access layer
│   ├── router/                   # Route definitions
│   ├── server/                   # Server initialization
│   ├── service/                  # Business logic
│   ├── sqlerr/                   # SQL error handling
│   ├── testing/                  # Testing utilities
│   └── validation/               # Validation utilities
├── static/                        # Static files
│   └── openapi.json              # OpenAPI specification
├── templates/                     # Template files
│   └── emails/                   # Email templates
├── .env.sample                    # Environment variable template
├── .gitignore
├── .golangci.yml                 # Linter configuration
├── README.md
├── Taskfile.yml                  # Task runner configuration
├── go.mod                        # Go module definition
└── go.sum                        # Go module checksums
```

## Internal Package Organization

### Why `internal/`?

The `internal` directory is a special Go convention:
- Code in `internal/` **cannot be imported** by external projects
- Enforces encapsulation at the language level
- Prevents accidental API exposure
- Makes it clear what's public vs private

### Package Breakdown

#### 1. `cmd/` - Application Entry Points

```
cmd/
└── go-boilerplate/
    └── main.go
```

**Purpose**: Application entry points (main packages)

**Contents**:
- `main.go`: Application bootstrap, initialization sequence, graceful shutdown

**Why separate `cmd/`?**
- Allows multiple binaries from same codebase
- Clear entry points
- Keeps main.go focused on initialization

**Key Responsibilities**:
- Load configuration
- Initialize dependencies
- Wire up layers
- Start server
- Handle shutdown signals

---

#### 2. `internal/config/` - Configuration Management

```
internal/config/
├── config.go           # Main configuration structs and loader
└── observability.go    # Observability-specific configuration
```

**Purpose**: Centralized configuration management

**Key Files**:
- `config.go`: Configuration structs, environment variable loading, validation
- `observability.go`: New Relic, logging, tracing configuration

**Why this structure?**
- Single source of truth for configuration
- Type-safe configuration
- Validation at startup
- Environment-based configuration

**Pattern Used**:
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

---

#### 3. `internal/database/` - Database Layer

```
internal/database/
├── database.go         # Database connection and pooling
├── migrator.go        # Migration runner
└── migrations/        # SQL migration files
    └── 001_setup.sql
```

**Purpose**: Database connection management and migrations

**Key Responsibilities**:
- PostgreSQL connection setup
- Connection pooling configuration
- Database tracing (pgx + New Relic)
- Migration execution

**Why separate migrations?**
- Version-controlled schema changes
- Reproducible database setup
- Easy rollback capability

---

#### 4. `internal/errs/` - Error Handling

```
internal/errs/
├── http.go     # HTTP error types and utilities
└── types.go    # Error constructor functions
```

**Purpose**: Structured error handling

**Key Types**:
- `HTTPError`: Structured HTTP errors with codes, messages, field errors
- Error constructors: `NewBadRequestError`, `NewNotFoundError`, etc.

**Why custom errors?**
- Consistent error responses
- Client-friendly error messages
- Field-level validation errors
- Actionable error responses

---

#### 5. `internal/handler/` - HTTP Handlers

```
internal/handler/
├── base.go         # Base handler utilities
├── handlers.go     # Handler aggregator
├── health.go       # Health check handler
└── openapi.go      # OpenAPI spec handler
```

**Purpose**: HTTP request/response handling

**Pattern**:
```go
type Handlers struct {
    Health  *HealthHandler
    OpenAPI *OpenAPIHandler
    // Add more handlers here
}
```

**Responsibilities**:
- Parse HTTP requests
- Validate input
- Call services
- Format responses
- Set HTTP status codes

**Does NOT**:
- Contain business logic
- Access database directly

---

#### 6. `internal/lib/` - Internal Libraries

```
internal/lib/
├── email/              # Email service
│   ├── client.go      # Email client
│   ├── emails.go      # Email sending functions
│   ├── preview.go     # Email preview (development)
│   └── templates.go   # Template management
├── job/               # Background job processing
│   ├── email_tasks.go # Email-related tasks
│   ├── handlers.go    # Task handlers
│   └── job.go         # Job service
└── utils/             # Utility functions
    └── utils.go
```

**Purpose**: Reusable internal libraries

**Why separate from services?**
- These are infrastructure concerns, not business logic
- Can be used by multiple services
- Clear separation of concerns

**Email Library**:
- Resend integration
- HTML template rendering
- Email preview for development

**Job Library**:
- Asynq integration
- Task definition and handling
- Queue management

---

#### 7. `internal/logger/` - Logging Infrastructure

```
internal/logger/
└── logger.go
```

**Purpose**: Centralized logging setup

**Features**:
- Zerolog integration
- New Relic log forwarding
- Structured logging
- Log level configuration
- pgx query logging

**Why separate logger package?**
- Consistent logging across application
- Easy to swap logging libraries
- Centralized log configuration

---

#### 8. `internal/middleware/` - HTTP Middleware

```
internal/middleware/
├── auth.go           # Authentication middleware
├── context.go        # Context enhancement utilities
├── global.go         # Global middleware (CORS, logging, etc.)
├── middlewares.go    # Middleware aggregator
├── rate_limit.go     # Rate limiting
├── request_id.go     # Request ID generation
└── tracing.go        # Distributed tracing
```

**Purpose**: HTTP middleware for cross-cutting concerns

**Key Middleware**:
- **Auth**: Clerk JWT validation
- **CORS**: Cross-origin resource sharing
- **Request ID**: Unique request tracking
- **Tracing**: New Relic distributed tracing
- **Rate Limiting**: Request rate limiting
- **Logging**: Request/response logging
- **Recovery**: Panic recovery

**Pattern**:
```go
type Middlewares struct {
    Global          *GlobalMiddlewares
    Auth            *AuthMiddleware
    ContextEnhancer *ContextEnhancer
    Tracing         *TracingMiddleware
    RateLimit       *RateLimitMiddleware
}
```

---

#### 9. `internal/model/` - Domain Models

```
internal/model/
└── base.go
```

**Purpose**: Domain entities and data structures

**Why separate models?**
- Shared across all layers
- No dependencies on other layers
- Clear domain representation
- Easy to understand data structures

**Common Patterns**:
```go
type BaseModel struct {
    ID        string    `json:"id" db:"id"`
    CreatedAt time.Time `json:"created_at" db:"created_at"`
    UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}
```

---

#### 10. `internal/repository/` - Data Access Layer

```
internal/repository/
└── repositories.go
```

**Purpose**: Database queries and data access

**Responsibilities**:
- SQL query execution
- Data mapping (DB ↔ Models)
- Transaction management
- Query optimization

**Pattern**:
```go
type Repositories struct {
    // Add repositories here
    // User *UserRepository
}
```

**Why separate repositories?**
- Isolates database logic
- Easy to test with test database
- Can swap database implementations
- Clear data access patterns

---

#### 11. `internal/router/` - Route Definitions

```
internal/router/
├── router.go    # Main router setup
└── system.go    # System routes (health, OpenAPI)
```

**Purpose**: HTTP route configuration

**Responsibilities**:
- Route registration
- Middleware application
- Route grouping
- Version management

**Pattern**:
```go
func NewRouter(s *server.Server, h *handler.Handlers, services *service.Services) *echo.Echo {
    router := echo.New()
    
    // Global middleware
    router.Use(/* ... */)
    
    // System routes
    registerSystemRoutes(router, h)
    
    // API routes
    v1 := router.Group("/api/v1")
    // Register v1 routes...
    
    return router
}
```

---

#### 12. `internal/server/` - Server Initialization

```
internal/server/
└── server.go
```

**Purpose**: Server struct and initialization

**Key Responsibilities**:
- Dependency container
- Infrastructure initialization (DB, Redis, Jobs)
- HTTP server configuration
- Graceful shutdown

**Server as Dependency Container**:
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
- Easy to pass to all layers
- Simplifies testing
- Clear lifecycle management

---

#### 13. `internal/service/` - Business Logic

```
internal/service/
├── auth.go        # Authentication service
└── services.go    # Service aggregator
```

**Purpose**: Business logic implementation

**Responsibilities**:
- Implement use cases
- Orchestrate repositories
- Business rule validation
- Call external services

**Pattern**:
```go
type Services struct {
    Auth *AuthService
    Job  *job.JobService
}
```

**Why separate services?**
- Isolates business logic
- Easy to test
- Reusable across handlers
- Clear business operations

---

#### 14. `internal/sqlerr/` - SQL Error Handling

```
internal/sqlerr/
├── error.go    # SQL error types
└── handler.go  # SQL error handler
```

**Purpose**: Convert database errors to application errors

**Why separate?**
- Isolates database-specific error handling
- Converts pgx errors to HTTPErrors
- Centralized error mapping
- Easy to maintain

**Example**:
```go
// Converts "unique constraint violation" to BadRequestError
// Converts "not found" to NotFoundError
```

---

#### 15. `internal/testing/` - Testing Utilities

```
internal/testing/
├── assertions.go    # Custom test assertions
├── container.go     # Testcontainers setup
├── helpers.go       # Test helper functions
├── server.go        # Test server creation
└── transaction.go   # Test transaction management
```

**Purpose**: Testing infrastructure and utilities

**Key Features**:
- Testcontainers for PostgreSQL
- Test server creation
- Transaction rollback for tests
- Custom assertions

**Why separate testing package?**
- Reusable test utilities
- Consistent test setup
- Easy integration testing
- Isolated test database

---

#### 16. `internal/validation/` - Validation Utilities

```
internal/validation/
└── utils.go
```

**Purpose**: Input validation helpers

**Why separate?**
- Reusable validation logic
- Consistent validation patterns
- Easy to extend

---

### Other Directories

#### `static/` - Static Files

```
static/
└── openapi.json
```

**Purpose**: Static assets served by the application

**Contents**:
- OpenAPI/Swagger specification
- Other static files

---

#### `templates/` - Template Files

```
templates/
└── emails/
    └── welcome.html
```

**Purpose**: HTML templates for emails

**Why templates?**
- Separation of content and code
- Easy to update email designs
- Supports dynamic content

---

## Why This Structure?

### 1. Scalability

**Easy to Add Features**:
- New handler? Add to `internal/handler/`
- New service? Add to `internal/service/`
- New repository? Add to `internal/repository/`

**Clear Boundaries**:
- Each package has a single responsibility
- Easy to locate code
- Prevents mixing concerns

### 2. Maintainability

**Predictable Structure**:
- New developers know where to look
- Consistent patterns across packages
- Easy to navigate

**Separation of Concerns**:
- Changes in one layer don't affect others
- Easy to refactor
- Clear dependencies

### 3. Testability

**Isolated Testing**:
- Test each layer independently
- Mock dependencies easily
- Integration tests in `internal/testing/`

**Test Utilities**:
- Shared test infrastructure
- Consistent test setup
- Easy to write tests

### 4. Go Best Practices

**Standard Layout**:
- Follows Go community conventions
- Uses `internal/` for encapsulation
- Clear `cmd/` for entry points

**Module Organization**:
- Single `go.mod` at backend root
- Clear module boundaries
- Proper dependency management

## Navigation Tips

### Finding Code

**Need to add a new endpoint?**
1. Add handler in `internal/handler/`
2. Add route in `internal/router/`
3. Add service in `internal/service/` (if needed)
4. Add repository in `internal/repository/` (if needed)

**Need to change configuration?**
1. Update structs in `internal/config/config.go`
2. Update `.env.sample`
3. Update validation rules

**Need to add background job?**
1. Define task in `internal/lib/job/`
2. Add handler in `internal/lib/job/handlers.go`
3. Enqueue from service layer

**Need to add middleware?**
1. Create file in `internal/middleware/`
2. Add to `Middlewares` struct
3. Apply in `internal/router/router.go`

## Summary

This folder structure provides:

✅ **Clear organization** - Easy to find code
✅ **Scalability** - Easy to add features
✅ **Maintainability** - Easy to modify code
✅ **Testability** - Easy to write tests
✅ **Go conventions** - Follows best practices
✅ **Separation of concerns** - Each package has single responsibility

The structure is designed to grow with your application while maintaining clarity and organization.
