# Error Handling

## Table of Contents
- [Overview](#overview)
- [Error Types](#error-types)
- [HTTP Error Structure](#http-error-structure)
- [Error Constructors](#error-constructors)
- [SQL Error Handling](#sql-error-handling)
- [Global Error Handler](#global-error-handler)
- [Best Practices](#best-practices)

## Overview

This application uses a **structured error handling system** with custom error types that provide consistent, client-friendly error responses while maintaining detailed logging for debugging.

### Key Features

- ✅ **Structured errors** - Consistent error format
- ✅ **HTTP status codes** - Proper status codes
- ✅ **Field-level errors** - Validation error details
- ✅ **Actionable errors** - Client actions (e.g., redirect)
- ✅ **SQL error conversion** - Database errors → HTTP errors
- ✅ **Detailed logging** - Full error context

## Error Types

### HTTPError

```go
// internal/errs/http.go
type HTTPError struct {
    Code     string       `json:"code"`
    Message  string       `json:"message"`
    Status   int          `json:"status"`
    Override bool         `json:"override"`
    Errors   []FieldError `json:"errors,omitempty"`
    Action   *Action      `json:"action,omitempty"`
}
```

**Fields**:
- `Code`: Machine-readable error code (e.g., "NOT_FOUND")
- `Message`: Human-readable error message
- `Status`: HTTP status code (e.g., 404)
- `Override`: Whether to override default error handling
- `Errors`: Field-level validation errors
- `Action`: Suggested client action

### FieldError

```go
type FieldError struct {
    Field string `json:"field"`
    Error string `json:"error"`
}
```

**Purpose**: Provide field-level validation errors

**Example**:
```json
{
  "code": "VALIDATION_ERROR",
  "message": "Validation failed",
  "status": 400,
  "errors": [
    {
      "field": "email",
      "error": "Invalid email format"
    },
    {
      "field": "password",
      "error": "Password must be at least 8 characters"
    }
  ]
}
```

### Action

```go
type ActionType string

const (
    ActionTypeRedirect ActionType = "redirect"
)

type Action struct {
    Type    ActionType `json:"type"`
    Message string     `json:"message"`
    Value   string     `json:"value"`
}
```

**Purpose**: Tell client what action to take

**Example**:
```json
{
  "code": "SUBSCRIPTION_REQUIRED",
  "message": "This feature requires a subscription",
  "status": 403,
  "action": {
    "type": "redirect",
    "message": "Upgrade to access this feature",
    "value": "/pricing"
  }
}
```

## HTTP Error Structure

### Error Response Format

```json
{
  "code": "NOT_FOUND",
  "message": "User not found",
  "status": 404,
  "override": false
}
```

**Why this format?**
- **code**: Programmatic error handling
- **message**: Display to user
- **status**: HTTP semantics
- **override**: Frontend error handling control

### Error Codes

Error codes are **UPPER_CASE_WITH_UNDERSCORES**:

```go
func MakeUpperCaseWithUnderscores(str string) string {
    return strings.ToUpper(strings.ReplaceAll(str, " ", "_"))
}
```

**Examples**:
- "Not Found" → "NOT_FOUND"
- "Bad Request" → "BAD_REQUEST"
- "Internal Server Error" → "INTERNAL_SERVER_ERROR"

## Error Constructors

### NewUnauthorizedError

```go
func NewUnauthorizedError(message string, override bool) *HTTPError {
    return &HTTPError{
        Code:     "UNAUTHORIZED",
        Message:  message,
        Status:   http.StatusUnauthorized,
        Override: override,
    }
}
```

**Usage**:
```go
if !authenticated {
    return errs.NewUnauthorizedError("Invalid credentials", false)
}
```

---

### NewForbiddenError

```go
func NewForbiddenError(message string, override bool) *HTTPError {
    return &HTTPError{
        Code:     "FORBIDDEN",
        Message:  message,
        Status:   http.StatusForbidden,
        Override: override,
    }
}
```

**Usage**:
```go
if !hasPermission {
    return errs.NewForbiddenError("Insufficient permissions", false)
}
```

---

### NewBadRequestError

```go
func NewBadRequestError(message string, override bool, code *string, errors []FieldError, action *Action) *HTTPError {
    formattedCode := "BAD_REQUEST"
    if code != nil {
        formattedCode = *code
    }
    
    return &HTTPError{
        Code:     formattedCode,
        Message:  message,
        Status:   http.StatusBadRequest,
        Override: override,
        Errors:   errors,
        Action:   action,
    }
}
```

**Usage**:
```go
// Simple bad request
return errs.NewBadRequestError("Invalid input", false, nil, nil, nil)

// With custom code
code := "INVALID_EMAIL"
return errs.NewBadRequestError("Email already exists", false, &code, nil, nil)

// With field errors
fieldErrors := []errs.FieldError{
    {Field: "email", Error: "Invalid format"},
    {Field: "password", Error: "Too short"},
}
return errs.NewBadRequestError("Validation failed", false, nil, fieldErrors, nil)
```

---

### NewNotFoundError

```go
func NewNotFoundError(message string, override bool, code *string) *HTTPError {
    formattedCode := "NOT_FOUND"
    if code != nil {
        formattedCode = *code
    }
    
    return &HTTPError{
        Code:     formattedCode,
        Message:  message,
        Status:   http.StatusNotFound,
        Override: override,
    }
}
```

**Usage**:
```go
if user == nil {
    return errs.NewNotFoundError("User not found", false, nil)
}
```

---

### NewInternalServerError

```go
func NewInternalServerError() *HTTPError {
    return &HTTPError{
        Code:     "INTERNAL_SERVER_ERROR",
        Message:  "Internal Server Error",
        Status:   http.StatusInternalServerError,
        Override: false,
    }
}
```

**Usage**:
```go
// Generic internal error
return errs.NewInternalServerError()
```

---

### ValidationError

```go
func ValidationError(err error) *HTTPError {
    return NewBadRequestError("Validation failed: "+err.Error(), false, nil, nil, nil)
}
```

**Usage**:
```go
if err := validate.Struct(input); err != nil {
    return errs.ValidationError(err)
}
```

## SQL Error Handling

### SQL Error Handler

```go
// internal/sqlerr/handler.go
func HandleError(err error) error {
    // If already an HTTPError, return as-is
    var httpErr *errs.HTTPError
    if errors.As(err, &httpErr) {
        return err
    }
    
    // Handle pgx errors
    var pgErr *pgconn.PgError
    if errors.As(err, &pgErr) {
        switch pgErr.Code {
        case "23505": // unique_violation
            return errs.NewBadRequestError(
                "Resource already exists",
                false,
                ptr("DUPLICATE_ENTRY"),
                nil,
                nil,
            )
        case "23503": // foreign_key_violation
            return errs.NewBadRequestError(
                "Referenced resource does not exist",
                false,
                ptr("FOREIGN_KEY_VIOLATION"),
                nil,
                nil,
            )
        case "23502": // not_null_violation
            return errs.NewBadRequestError(
                "Required field is missing",
                false,
                ptr("NOT_NULL_VIOLATION"),
                nil,
                nil,
            )
        }
    }
    
    // Handle no rows error
    if errors.Is(err, pgx.ErrNoRows) {
        return errs.NewNotFoundError("Resource not found", false, nil)
    }
    
    // Unknown error - return internal server error
    return errs.NewInternalServerError()
}
```

### PostgreSQL Error Codes

| Code | Name | HTTP Status | Error Code |
|------|------|-------------|------------|
| 23505 | unique_violation | 400 | DUPLICATE_ENTRY |
| 23503 | foreign_key_violation | 400 | FOREIGN_KEY_VIOLATION |
| 23502 | not_null_violation | 400 | NOT_NULL_VIOLATION |
| - | ErrNoRows | 404 | NOT_FOUND |

**Why convert SQL errors?**
- Client-friendly messages
- Consistent error format
- Hide database details
- Proper HTTP status codes

## Global Error Handler

### Implementation

```go
// internal/middleware/global.go
func (global *GlobalMiddlewares) GlobalErrorHandler(err error, c echo.Context) {
    // 1. Convert database errors to HTTP errors
    originalErr := err
    
    var httpErr *errs.HTTPError
    if !errors.As(err, &httpErr) {
        var echoErr *echo.HTTPError
        if errors.As(err, &echoErr) {
            if echoErr.Code == http.StatusNotFound {
                err = errs.NewNotFoundError("Route not found", false, nil)
            }
        } else {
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

### Error Handling Flow

```
Error occurs
  ↓
Is HTTPError? → Yes → Use as-is
  ↓ No
Is Echo 404? → Yes → Convert to NotFoundError
  ↓ No
Is SQL error? → Yes → Convert via sqlerr.HandleError
  ↓ No
Default to InternalServerError
  ↓
Log error with full context
  ↓
Send JSON error response
```

## Best Practices

### 1. Use Appropriate Error Types

```go
// ✅ Good: Specific error types
if user == nil {
    return errs.NewNotFoundError("User not found", false, nil)
}

if !hasPermission {
    return errs.NewForbiddenError("Insufficient permissions", false)
}

// ❌ Bad: Generic errors
return errors.New("error")
```

### 2. Provide Helpful Messages

```go
// ✅ Good: Helpful message
return errs.NewBadRequestError("Email must be a valid email address", false, nil, nil, nil)

// ❌ Bad: Vague message
return errs.NewBadRequestError("Invalid input", false, nil, nil, nil)
```

### 3. Use Field Errors for Validation

```go
// ✅ Good: Field-level errors
fieldErrors := []errs.FieldError{
    {Field: "email", Error: "Invalid email format"},
    {Field: "password", Error: "Must be at least 8 characters"},
}
return errs.NewBadRequestError("Validation failed", false, nil, fieldErrors, nil)

// ❌ Bad: Generic message
return errs.NewBadRequestError("Invalid email and password", false, nil, nil, nil)
```

### 4. Don't Expose Internal Details

```go
// ✅ Good: Generic message
return errs.NewInternalServerError()

// ❌ Bad: Exposes internals
return errs.NewInternalServerError().WithMessage("Database connection failed: " + err.Error())
```

### 5. Log Original Errors

```go
// ✅ Good: Log original error
logger.Error().Err(originalErr).Msg("Failed to create user")
return errs.NewInternalServerError()

// ❌ Bad: Lose error context
return errs.NewInternalServerError()
```

### 6. Use Error Wrapping

```go
// ✅ Good: Wrap errors
if err != nil {
    return fmt.Errorf("failed to create user: %w", err)
}

// ❌ Bad: Lose error chain
if err != nil {
    return errors.New("failed to create user")
}
```

### 7. Handle SQL Errors Consistently

```go
// ✅ Good: Let sqlerr handle it
if err != nil {
    return sqlerr.HandleError(err)
}

// ❌ Bad: Manual handling
if err != nil {
    if strings.Contains(err.Error(), "duplicate") {
        return errs.NewBadRequestError("Duplicate", false, nil, nil, nil)
    }
}
```

## Error Response Examples

### Simple Error

**Request**:
```
GET /api/v1/users/invalid-id
```

**Response** (404):
```json
{
  "code": "NOT_FOUND",
  "message": "User not found",
  "status": 404,
  "override": false
}
```

---

### Validation Error

**Request**:
```
POST /api/v1/users
{
  "email": "invalid-email",
  "password": "123"
}
```

**Response** (400):
```json
{
  "code": "VALIDATION_ERROR",
  "message": "Validation failed",
  "status": 400,
  "override": false,
  "errors": [
    {
      "field": "email",
      "error": "Invalid email format"
    },
    {
      "field": "password",
      "error": "Password must be at least 8 characters"
    }
  ]
}
```

---

### Error with Action

**Request**:
```
GET /api/v1/premium-feature
```

**Response** (403):
```json
{
  "code": "SUBSCRIPTION_REQUIRED",
  "message": "This feature requires a premium subscription",
  "status": 403,
  "override": false,
  "action": {
    "type": "redirect",
    "message": "Upgrade to premium",
    "value": "/pricing"
  }
}
```

## Summary

The error handling system provides:

✅ **Structured errors** - Consistent format
✅ **Client-friendly** - Helpful messages
✅ **Type-safe** - Custom error types
✅ **SQL conversion** - Database errors → HTTP errors
✅ **Detailed logging** - Full error context
✅ **Actionable** - Client actions

**Key Takeaways**:
1. Use custom HTTPError types
2. Provide helpful error messages
3. Use field errors for validation
4. Don't expose internal details
5. Log original errors
6. Handle SQL errors consistently
7. Return appropriate HTTP status codes
