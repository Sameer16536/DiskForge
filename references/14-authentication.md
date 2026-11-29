# Authentication

## Table of Contents
- [Overview](#overview)
- [Clerk Integration](#clerk-integration)
- [Auth Middleware](#auth-middleware)
- [Protected Routes](#protected-routes)
- [User Context](#user-context)
- [Best Practices](#best-practices)

## Overview

This application uses **Clerk** for authentication, providing production-ready user management with JWT validation, multi-tenancy, and organization support.

## Clerk Integration

### Configuration

```bash
BOILERPLATE_AUTH_SECRET_KEY=sk_test_...
```

### Why Clerk?

**Benefits**:
- ✅ Production-ready authentication
- ✅ JWT validation
- ✅ Multi-tenancy support
- ✅ Organization/team management
- ✅ Social login providers
- ✅ Email/password authentication
- ✅ MFA support
- ✅ User management UI

## Auth Middleware

### Middleware Implementation

```go
// internal/middleware/auth.go
func (auth *AuthMiddleware) RequireAuth(next echo.HandlerFunc) echo.HandlerFunc {
    return echo.WrapMiddleware(
        clerkhttp.WithHeaderAuthorization(
            clerkhttp.AuthorizationFailureHandler(/* ... */)))(
        func(c echo.Context) error {
            // 1. Get session claims from context
            claims, ok := clerk.SessionClaimsFromContext(c.Request().Context())
            
            if !ok {
                return errs.NewUnauthorizedError("Unauthorized", false)
            }
            
            // 2. Add user context
            c.Set("user_id", claims.Subject)
            c.Set("user_role", claims.ActiveOrganizationRole)
            c.Set("permissions", claims.Claims.ActiveOrganizationPermissions)
            
            // 3. Log authentication
            auth.server.Logger.Info().
                Str("user_id", claims.Subject).
                Msg("User authenticated successfully")
            
            return next(c)
        })
}
```

### How It Works

1. **JWT Validation**: Clerk SDK validates JWT token
2. **Extract Claims**: Get user information from token
3. **Add Context**: Store user info in request context
4. **Continue**: Call next handler

## Protected Routes

### Protecting Routes

```go
// Unprotected route
router.GET("/health", handler.Health.Check)

// Protected route
router.GET("/profile", handler.Profile.Get, middlewares.Auth.RequireAuth)

// Protected group
api := router.Group("/api/v1", middlewares.Auth.RequireAuth)
api.GET("/users", handler.Users.List)
api.POST("/users", handler.Users.Create)
```

## User Context

### Accessing User Info

```go
// In handler
func (h *ProfileHandler) Get(c echo.Context) error {
    userID := c.Get("user_id").(string)
    userRole := c.Get("user_role").(string)
    
    // Use user info...
}
```

### Helper Functions

```go
// internal/middleware/context.go
func GetUserID(c echo.Context) string {
    if userID, ok := c.Get("user_id").(string); ok {
        return userID
    }
    return ""
}

func GetUserRole(c echo.Context) string {
    if role, ok := c.Get("user_role").(string); ok {
        return role
    }
    return ""
}
```

## Best Practices

### 1. Protect Sensitive Routes

```go
// ✅ Good: Protected
router.GET("/admin/users", handler.Admin.Users, middlewares.Auth.RequireAuth)

// ❌ Bad: Unprotected
router.GET("/admin/users", handler.Admin.Users)
```

### 2. Check Permissions

```go
// ✅ Good: Check role
func (h *AdminHandler) DeleteUser(c echo.Context) error {
    role := middleware.GetUserRole(c)
    if role != "admin" {
        return errs.NewForbiddenError("Admin access required", false)
    }
    // ...
}
```

### 3. Use User Context in Logs

```go
// ✅ Good: Include user_id
logger.Info().
    Str("user_id", middleware.GetUserID(c)).
    Msg("User updated profile")
```

### 4. Handle Auth Errors Gracefully

```go
// ✅ Good: Clear error message
if !authenticated {
    return errs.NewUnauthorizedError("Please log in to continue", false)
}

// ❌ Bad: Generic error
if !authenticated {
    return errors.New("error")
}
```

## Summary

The authentication system provides:

✅ **JWT validation** - Secure token verification
✅ **User context** - Access user info in handlers
✅ **Protected routes** - Easy route protection
✅ **Multi-tenancy** - Organization support
✅ **Production-ready** - Clerk handles complexity

**Key Takeaways**:
1. Use Clerk for authentication
2. Protect sensitive routes
3. Check permissions in handlers
4. Use user context in logs
5. Handle auth errors gracefully
