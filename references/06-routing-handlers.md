# Routing & Handlers

## Table of Contents
- [Overview](#overview)
- [Router Setup](#router-setup)
- [Handler Pattern](#handler-pattern)
- [Route Registration](#route-registration)
- [Request Flow](#request-flow)
- [Best Practices](#best-practices)

## Overview

The routing layer maps HTTP requests to handler functions, while handlers process requests and return responses. This layer is the entry point for all HTTP traffic.

## Router Setup

### Router Initialization

```go
// internal/router/router.go
func NewRouter(s *server.Server, h *handler.Handlers, services *service.Services) *echo.Echo {
    middlewares := middleware.NewMiddlewares(s)
    
    router := echo.New()
    
    // Set custom error handler
    router.HTTPErrorHandler = middlewares.Global.GlobalErrorHandler
    
    // Apply global middleware
    router.Use(
        echoMiddleware.RateLimiterWithConfig(...),
        middlewares.Global.CORS(),
        middlewares.Global.Secure(),
        middleware.RequestID(),
        middlewares.Tracing.NewRelicMiddleware(),
        middlewares.Tracing.EnhanceTracing(),
        middlewares.ContextEnhancer.EnhanceContext(),
        middlewares.Global.RequestLogger(),
        middlewares.Global.Recover(),
    )
    
    // Register routes
    registerSystemRoutes(router, h)
    
    // API versioning
    v1 := router.Group("/api/v1")
    // Register v1 routes...
    
    return router
}
```

### System Routes

```go
// internal/router/system.go
func registerSystemRoutes(router *echo.Echo, h *handler.Handlers) {
    router.GET("/health", h.Health.Check)
    router.GET("/openapi.json", h.OpenAPI.Spec)
}
```

**Why separate system routes?**
- Not versioned (always available)
- Infrastructure endpoints
- Used by monitoring/load balancers

## Handler Pattern

### Handler Structure

```go
// internal/handler/health.go
type HealthHandler struct {
    server *server.Server
}

func NewHealthHandler(s *server.Server) *HealthHandler {
    return &HealthHandler{
        server: s,
    }
}

func (h *HealthHandler) Check(c echo.Context) error {
    // 1. Perform health checks
    status := "healthy"
    
    // 2. Return response
    return c.JSON(http.StatusOK, map[string]string{
        "status": status,
    })
}
```

### Handler Responsibilities

**Handlers should**:
- ✅ Parse request (query params, path params, body)
- ✅ Validate input
- ✅ Call service layer
- ✅ Format response
- ✅ Set HTTP status codes

**Handlers should NOT**:
- ❌ Contain business logic
- ❌ Access database directly
- ❌ Manage transactions
- ❌ Call external APIs directly

## Route Registration

### Basic Route

```go
router.GET("/users/:id", handler.GetUser)
```

### Route with Middleware

```go
router.GET("/protected", handler.Protected, middlewares.Auth.RequireAuth)
```

### Route Groups

```go
// API v1
v1 := router.Group("/api/v1")
v1.GET("/users", handler.ListUsers)
v1.POST("/users", handler.CreateUser)

// Admin routes (with auth)
admin := v1.Group("/admin", middlewares.Auth.RequireAuth)
admin.GET("/stats", handler.GetStats)
```

## Request Flow

```
HTTP Request
  ↓
Global Middleware (rate limit, CORS, etc.)
  ↓
Router matches route
  ↓
Route-specific middleware (auth, etc.)
  ↓
Handler
  ├─ Parse request
  ├─ Validate input
  ├─ Call service
  └─ Format response
  ↓
Response
```

## Best Practices

### 1. Keep Handlers Thin

```go
// ✅ Good: Thin handler
func (h *UserHandler) Create(c echo.Context) error {
    var input CreateUserInput
    if err := c.Bind(&input); err != nil {
        return errs.ValidationError(err)
    }
    
    user, err := h.service.CreateUser(c.Request().Context(), input)
    if err != nil {
        return err
    }
    
    return c.JSON(http.StatusCreated, user)
}

// ❌ Bad: Fat handler with business logic
func (h *UserHandler) Create(c echo.Context) error {
    // 100 lines of validation, hashing, database access...
}
```

### 2. Use Proper HTTP Status Codes

- **200 OK**: Successful GET, PUT, PATCH
- **201 Created**: Successful POST
- **204 No Content**: Successful DELETE
- **400 Bad Request**: Invalid input
- **401 Unauthorized**: Not authenticated
- **403 Forbidden**: Not authorized
- **404 Not Found**: Resource not found
- **500 Internal Server Error**: Server error

### 3. Validate Input

```go
type CreateUserInput struct {
    Email    string `json:"email" validate:"required,email"`
    Password string `json:"password" validate:"required,min=8"`
}

func (h *UserHandler) Create(c echo.Context) error {
    var input CreateUserInput
    if err := c.Bind(&input); err != nil {
        return errs.ValidationError(err)
    }
    
    if err := validate.Struct(input); err != nil {
        return errs.ValidationError(err)
    }
    
    // ...
}
```

### 4. Use Context for Cancellation

```go
func (h *UserHandler) Create(c echo.Context) error {
    ctx := c.Request().Context()
    
    user, err := h.service.CreateUser(ctx, input)
    // ...
}
```

## Summary

The routing and handler layer provides:

✅ **Clean routing** - Clear URL structure
✅ **Middleware support** - Cross-cutting concerns
✅ **Type-safe handlers** - Compile-time checking
✅ **Proper separation** - Handlers delegate to services
✅ **Consistent patterns** - Easy to add new endpoints

**Key Takeaways**:
1. Keep handlers thin
2. Delegate to service layer
3. Use proper HTTP status codes
4. Validate all input
5. Use context for cancellation
