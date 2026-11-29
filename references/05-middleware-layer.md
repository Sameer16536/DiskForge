# Middleware Layer

## Table of Contents
- [Overview](#overview)
- [Middleware Architecture](#middleware-architecture)
- [Global Middleware](#global-middleware)
- [Authentication Middleware](#authentication-middleware)
- [Tracing Middleware](#tracing-middleware)
- [Context Enhancement](#context-enhancement)
- [Rate Limiting](#rate-limiting)
- [Request ID](#request-id)
- [Middleware Order](#middleware-order)
- [Best Practices](#best-practices)

## Overview

Middleware in this application handles **cross-cutting concerns** that apply to multiple routes. The middleware layer is organized into specialized components, each handling a specific responsibility.

### Middleware Structure

```go
// internal/middleware/middlewares.go
type Middlewares struct {
    Global          *GlobalMiddlewares
    Auth            *AuthMiddleware
    ContextEnhancer *ContextEnhancer
    Tracing         *TracingMiddleware
    RateLimit       *RateLimitMiddleware
}
```

## Middleware Architecture

### Aggregator Pattern

```go
func NewMiddlewares(s *server.Server) *Middlewares {
    var nrApp *newrelic.Application
    if s.LoggerService != nil {
        nrApp = s.LoggerService.GetApplication()
    }
    
    return &Middlewares{
        Global:          NewGlobalMiddlewares(s),
        Auth:            NewAuthMiddleware(s),
        ContextEnhancer: NewContextEnhancer(s),
        Tracing:         NewTracingMiddleware(s, nrApp),
        RateLimit:       NewRateLimitMiddleware(s),
    }
}
```

**Why this pattern?**
- Organized by responsibility
- Easy to add new middleware
- Clear dependencies
- Testable in isolation

## Global Middleware

### CORS Middleware

```go
func (global *GlobalMiddlewares) CORS() echo.MiddlewareFunc {
    return middleware.CORSWithConfig(middleware.CORSConfig{
        AllowOrigins: global.server.Config.Server.CORSAllowedOrigins,
    })
}
```

**Purpose**: Handle Cross-Origin Resource Sharing

**Configuration**:
```bash
BOILERPLATE_SERVER_CORS_ALLOWED_ORIGINS=http://localhost:3000,https://app.example.com
```

**Why configurable?**
- Different origins per environment
- Security: Only allow trusted origins
- Flexibility: Easy to add new frontends

---

### Security Headers Middleware

```go
func (global *GlobalMiddlewares) Secure() echo.MiddlewareFunc {
    return middleware.Secure()
}
```

**Purpose**: Add security headers to responses

**Headers Added**:
- `X-XSS-Protection`: Prevents XSS attacks
- `X-Content-Type-Options`: Prevents MIME sniffing
- `X-Frame-Options`: Prevents clickjacking
- `Strict-Transport-Security`: Enforces HTTPS

**Why important?**
- Defense in depth
- Protects against common attacks
- Industry best practice

---

### Request Logger Middleware

```go
func (global *GlobalMiddlewares) RequestLogger() echo.MiddlewareFunc {
    return middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
        LogURI:     true,
        LogStatus:  true,
        LogError:   true,
        LogLatency: true,
        LogHost:    true,
        LogMethod:  true,
        LogURIPath: true,
        LogValuesFunc: func(c echo.Context, v middleware.RequestLoggerValues) error {
            // Custom logging logic
            logger := GetLogger(c)
            
            // Determine log level based on status code
            var e *zerolog.Event
            switch {
            case statusCode >= 500:
                e = logger.Error().Err(v.Error)
            case statusCode >= 400:
                e = logger.Warn()
            default:
                e = logger.Info()
            }
            
            e.
                Dur("latency", v.Latency).
                Int("status", statusCode).
                Str("method", v.Method).
                Str("uri", v.URI).
                Str("host", v.Host).
                Str("ip", c.RealIP()).
                Str("user_agent", c.Request().UserAgent()).
                Msg("API")
            
            return nil
        },
    })
}
```

**What it logs**:
- Request method, URI, host
- Response status code
- Request latency
- Client IP and user agent
- Request ID (from context)
- User ID (from context, if authenticated)
- Error details (if any)

**Log Levels**:
- **5xx errors**: ERROR level
- **4xx errors**: WARN level
- **2xx/3xx**: INFO level

**Why custom logging?**
- Structured logs (JSON)
- Correlation with request ID
- User context included
- New Relic integration

---

### Recovery Middleware

```go
func (global *GlobalMiddlewares) Recover() echo.MiddlewareFunc {
    return middleware.Recover()
}
```

**Purpose**: Recover from panics and return 500 error

**Why important?**
- Prevents server crashes
- Logs panic stack trace
- Returns proper error response
- Keeps server running

---

### Global Error Handler

```go
func (global *GlobalMiddlewares) GlobalErrorHandler(err error, c echo.Context) {
    // 1. Convert database errors to HTTP errors
    originalErr := err
    
    var httpErr *errs.HTTPError
    if !errors.As(err, &httpErr) {
        // Handle Echo errors
        var echoErr *echo.HTTPError
        if errors.As(err, &echoErr) {
            if echoErr.Code == http.StatusNotFound {
                err = errs.NewNotFoundError("Route not found", false, nil)
            }
        } else {
            // Convert SQL errors
            err = sqlerr.HandleError(err)
        }
    }
    
    // 2. Extract error details
    var status int
    var code string
    var message string
    var fieldErrors []errs.FieldError
    var action *errs.Action
    
    switch {
    case errors.As(err, &httpErr):
        status = httpErr.Status
        code = httpErr.Code
        message = httpErr.Message
        fieldErrors = httpErr.Errors
        action = httpErr.Action
    case errors.As(err, &echoErr):
        status = echoErr.Code
        code = errs.MakeUpperCaseWithUnderscores(http.StatusText(status))
        message = http.StatusText(echoErr.Code)
    default:
        status = http.StatusInternalServerError
        code = "INTERNAL_SERVER_ERROR"
        message = "Internal Server Error"
    }
    
    // 3. Log error with context
    logger := *GetLogger(c)
    logger.Error().Stack().
        Err(originalErr).
        Int("status", status).
        Str("error_code", code).
        Msg(message)
    
    // 4. Send error response
    if !c.Response().Committed {
        _ = c.JSON(status, errs.HTTPError{
            Code:     code,
            Message:  message,
            Status:   status,
            Override: httpErr != nil && httpErr.Override,
            Errors:   fieldErrors,
            Action:   action,
        })
    }
}
```

**Error Handling Flow**:
1. Convert database errors → HTTP errors
2. Handle Echo framework errors
3. Extract error details
4. Log with full context
5. Return JSON error response

**Why this approach?**
- Consistent error responses
- Detailed logging
- Client-friendly messages
- SQL error conversion

## Authentication Middleware

```go
// internal/middleware/auth.go
type AuthMiddleware struct {
    server *server.Server
}

func (auth *AuthMiddleware) RequireAuth(next echo.HandlerFunc) echo.HandlerFunc {
    return echo.WrapMiddleware(
        clerkhttp.WithHeaderAuthorization(
            clerkhttp.AuthorizationFailureHandler(/* ... */)))(
        func(c echo.Context) error {
            claims, ok := clerk.SessionClaimsFromContext(c.Request().Context())
            
            if !ok {
                return errs.NewUnauthorizedError("Unauthorized", false)
            }
            
            // Add user context
            c.Set("user_id", claims.Subject)
            c.Set("user_role", claims.ActiveOrganizationRole)
            c.Set("permissions", claims.Claims.ActiveOrganizationPermissions)
            
            return next(c)
        })
}
```

**What it does**:
1. Validates JWT token from Authorization header
2. Extracts user claims
3. Adds user context to request
4. Returns 401 if invalid

**Context Added**:
- `user_id`: User identifier
- `user_role`: User's role in organization
- `permissions`: User's permissions

**Usage**:
```go
// Protect a route
router.GET("/protected", handler.Protected, middlewares.Auth.RequireAuth)
```

**Why Clerk?**
- Production-ready authentication
- JWT validation
- Multi-tenancy support
- Organization management

## Tracing Middleware

```go
// internal/middleware/tracing.go
type TracingMiddleware struct {
    server *server.Server
    nrApp  *newrelic.Application
}

func (t *TracingMiddleware) NewRelicMiddleware() echo.MiddlewareFunc {
    return nrecho.Middleware(t.nrApp)
}

func (t *TracingMiddleware) EnhanceTracing() echo.MiddlewareFunc {
    return func(next echo.HandlerFunc) echo.HandlerFunc {
        return func(c echo.Context) error {
            // Get New Relic transaction from context
            txn := newrelic.FromContext(c.Request().Context())
            
            if txn != nil {
                // Add custom attributes
                txn.AddAttribute("request_id", GetRequestID(c))
                txn.AddAttribute("user_id", GetUserID(c))
                txn.AddAttribute("method", c.Request().Method)
                txn.AddAttribute("path", c.Path())
                txn.AddAttribute("ip", c.RealIP())
            }
            
            return next(c)
        }
    }
}
```

**What it does**:
1. Creates New Relic transaction
2. Adds custom attributes
3. Tracks request performance
4. Enables distributed tracing

**Attributes Added**:
- Request ID
- User ID
- HTTP method
- Request path
- Client IP

**Why New Relic?**
- APM monitoring
- Distributed tracing
- Performance insights
- Error tracking

## Context Enhancement

```go
// internal/middleware/context.go
type ContextEnhancer struct {
    server *server.Server
}

func (ce *ContextEnhancer) EnhanceContext() echo.MiddlewareFunc {
    return func(next echo.HandlerFunc) echo.HandlerFunc {
        return func(c echo.Context) error {
            // Create enhanced logger with request context
            logger := ce.server.Logger.With().
                Str("request_id", GetRequestID(c)).
                Str("method", c.Request().Method).
                Str("path", c.Path()).
                Str("ip", c.RealIP()).
                Logger()
            
            // Add user context if available
            if userID := GetUserID(c); userID != "" {
                logger = logger.With().Str("user_id", userID).Logger()
            }
            
            // Add trace context if available
            txn := newrelic.FromContext(c.Request().Context())
            if txn != nil {
                metadata := txn.GetLinkingMetadata()
                logger = logger.With().
                    Str("trace.id", metadata.TraceID).
                    Str("span.id", metadata.SpanID).
                    Logger()
            }
            
            // Store enhanced logger in context
            c.Set("logger", &logger)
            
            return next(c)
        }
    }
}
```

**What it adds to logger**:
- Request ID
- HTTP method and path
- Client IP
- User ID (if authenticated)
- Trace ID and Span ID (New Relic)

**Why enhance context?**
- Automatic correlation in logs
- No need to pass logger around
- Consistent logging
- Distributed tracing support

**Usage**:
```go
logger := middleware.GetLogger(c)
logger.Info().Msg("Processing request")
// Automatically includes request_id, user_id, trace_id, etc.
```

## Rate Limiting

```go
// Applied in router
echoMiddleware.RateLimiterWithConfig(echoMiddleware.RateLimiterConfig{
    Store: echoMiddleware.NewRateLimiterMemoryStore(rate.Limit(20)),
    DenyHandler: func(c echo.Context, identifier string, err error) error {
        // Record metrics
        if rateLimitMiddleware := middlewares.RateLimit; rateLimitMiddleware != nil {
            rateLimitMiddleware.RecordRateLimitHit(c.Path())
        }
        
        // Log rate limit
        s.Logger.Warn().
            Str("request_id", middleware.GetRequestID(c)).
            Str("identifier", identifier).
            Str("path", c.Path()).
            Str("method", c.Request().Method).
            Str("ip", c.RealIP()).
            Msg("rate limit exceeded")
        
        return echo.NewHTTPError(http.StatusTooManyRequests, "Rate limit exceeded")
    },
})
```

**Configuration**:
- **Limit**: 20 requests per second
- **Store**: In-memory (per instance)
- **Identifier**: Client IP

**Why rate limiting?**
- Prevent abuse
- Protect resources
- Fair usage
- DDoS protection

**Production Considerations**:
- Use Redis store for distributed rate limiting
- Adjust limits based on traffic
- Different limits per endpoint

## Request ID

```go
// internal/middleware/request_id.go
func RequestID() echo.MiddlewareFunc {
    return func(next echo.HandlerFunc) echo.HandlerFunc {
        return func(c echo.Context) error {
            req := c.Request()
            res := c.Response()
            
            rid := req.Header.Get(echo.HeaderXRequestID)
            if rid == "" {
                rid = uuid.New().String()
            }
            
            res.Header().Set(echo.HeaderXRequestID, rid)
            c.Set("request_id", rid)
            
            return next(c)
        }
    }
}
```

**What it does**:
1. Checks for existing X-Request-ID header
2. Generates new UUID if not present
3. Sets response header
4. Stores in context

**Why request ID?**
- Trace requests across services
- Correlate logs
- Debug issues
- Client can track requests

## Middleware Order

### Application Order

```go
router.Use(
    // 1. Rate Limiting (first line of defense)
    echoMiddleware.RateLimiter(...),
    
    // 2. CORS (allow cross-origin)
    middlewares.Global.CORS(),
    
    // 3. Security Headers
    middlewares.Global.Secure(),
    
    // 4. Request ID (generate early)
    middleware.RequestID(),
    
    // 5. New Relic Tracing (start transaction)
    middlewares.Tracing.NewRelicMiddleware(),
    
    // 6. Enhance Tracing (add attributes)
    middlewares.Tracing.EnhanceTracing(),
    
    // 7. Context Enhancement (create logger)
    middlewares.ContextEnhancer.EnhanceContext(),
    
    // 8. Request Logger (log with context)
    middlewares.Global.RequestLogger(),
    
    // 9. Recovery (catch panics)
    middlewares.Global.Recover(),
)
```

### Why This Order?

1. **Rate Limiting First**: Reject early, save resources
2. **CORS Second**: Handle preflight requests
3. **Security Third**: Add security headers
4. **Request ID Fourth**: Available for all downstream middleware
5. **Tracing Fifth**: Start APM transaction
6. **Enhance Tracing Sixth**: Add custom attributes
7. **Context Enhancement Seventh**: Create enhanced logger
8. **Request Logger Eighth**: Log with full context
9. **Recovery Last**: Catch any panics

### Request Flow

```
Request
  ↓
Rate Limiting (reject if exceeded)
  ↓
CORS (handle preflight)
  ↓
Security Headers (add headers)
  ↓
Request ID (generate/extract)
  ↓
New Relic (start transaction)
  ↓
Enhance Tracing (add attributes)
  ↓
Context Enhancement (create logger)
  ↓
Request Logger (log request)
  ↓
Recovery (wrap in panic handler)
  ↓
Route-Specific Middleware (e.g., Auth)
  ↓
Handler
  ↓
Response
```

## Best Practices

### 1. Keep Middleware Focused

Each middleware should have a single responsibility.

❌ **Bad**:
```go
func DoEverything() echo.MiddlewareFunc {
    // Auth + logging + tracing + ...
}
```

✅ **Good**:
```go
func Auth() echo.MiddlewareFunc { /* only auth */ }
func Logging() echo.MiddlewareFunc { /* only logging */ }
```

### 2. Use Context for Request-Scoped Data

```go
// Set in middleware
c.Set("user_id", userID)

// Get in handler
userID := middleware.GetUserID(c)
```

### 3. Fail Fast

```go
if !authenticated {
    return errs.NewUnauthorizedError("Unauthorized", false)
    // Don't call next(c)
}
```

### 4. Log with Context

```go
logger := middleware.GetLogger(c)
logger.Info().Msg("Processing request")
// Automatically includes request_id, user_id, etc.
```

### 5. Order Matters

Always apply middleware in the correct order.

### 6. Use Middleware Aggregator

```go
type Middlewares struct {
    Global *GlobalMiddlewares
    Auth   *AuthMiddleware
    // ...
}
```

## Summary

The middleware layer provides:

✅ **Cross-cutting concerns** - Applied to all/many routes
✅ **Request enhancement** - Add context, IDs, logging
✅ **Security** - Auth, CORS, rate limiting, headers
✅ **Observability** - Logging, tracing, monitoring
✅ **Error handling** - Consistent error responses
✅ **Organized structure** - Clear responsibilities

**Key Takeaways**:
1. Middleware handles cross-cutting concerns
2. Order matters
3. Use context for request-scoped data
4. Keep middleware focused
5. Log with enhanced context
