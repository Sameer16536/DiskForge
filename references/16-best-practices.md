# Best Practices & Tips

## Table of Contents
- [Go Best Practices](#go-best-practices)
- [Architecture Patterns](#architecture-patterns)
- [Error Handling](#error-handling)
- [Database](#database)
- [Testing](#testing)
- [Performance](#performance)
- [Security](#security)
- [Deployment](#deployment)

## Go Best Practices

### 1. Use Meaningful Variable Names

```go
// ✅ Good
func CreateUser(email string, password string) (*User, error) {
    hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
    if err != nil {
        return nil, fmt.Errorf("failed to hash password: %w", err)
    }
    // ...
}

// ❌ Bad
func CreateUser(e string, p string) (*User, error) {
    h, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
    // ...
}
```

### 2. Handle Errors Explicitly

```go
// ✅ Good
if err != nil {
    return fmt.Errorf("failed to create user: %w", err)
}

// ❌ Bad
_ = someFunction()  // Ignoring error
```

### 3. Use defer for Cleanup

```go
// ✅ Good
func ProcessFile(filename string) error {
    file, err := os.Open(filename)
    if err != nil {
        return err
    }
    defer file.Close()  // Always closes
    
    // Process file...
    return nil
}
```

### 4. Use Context for Cancellation

```go
// ✅ Good
func FetchData(ctx context.Context) error {
    req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
    resp, err := client.Do(req)
    // ...
}

// ❌ Bad
func FetchData() error {
    resp, err := http.Get(url)  // No cancellation
    // ...
}
```

### 5. Prefer Composition Over Inheritance

```go
// ✅ Good: Composition
type UserService struct {
    repo   *UserRepository
    email  *EmailService
    logger *zerolog.Logger
}

// ❌ Bad: Go doesn't have inheritance
```

### 6. Use Interfaces for Abstraction

```go
// ✅ Good
type EmailSender interface {
    SendEmail(to, subject, body string) error
}

type UserService struct {
    emailSender EmailSender  // Can be mocked
}

// ❌ Bad
type UserService struct {
    emailClient *resend.Client  // Hard to mock
}
```

### 7. Keep Functions Small

```go
// ✅ Good: Single responsibility
func CreateUser(email, password string) (*User, error) {
    if err := validateEmail(email); err != nil {
        return nil, err
    }
    
    hashedPassword, err := hashPassword(password)
    if err != nil {
        return nil, err
    }
    
    return saveUser(email, hashedPassword)
}

// ❌ Bad: Too many responsibilities
func CreateUser(email, password string) (*User, error) {
    // 100 lines of validation, hashing, saving, emailing, logging...
}
```

### 8. Use Struct Tags Properly

```go
type User struct {
    ID        string    `json:"id" db:"id" validate:"required,uuid"`
    Email     string    `json:"email" db:"email" validate:"required,email"`
    CreatedAt time.Time `json:"created_at" db:"created_at"`
}
```

### 9. Initialize Structs with Constructors

```go
// ✅ Good
func NewUserService(repo *UserRepository) *UserService {
    return &UserService{
        repo: repo,
    }
}

// ❌ Bad
service := &UserService{}  // Uninitialized fields
```

### 10. Use Constants for Magic Values

```go
// ✅ Good
const (
    DefaultPageSize = 20
    MaxPageSize     = 100
)

func GetUsers(page, size int) ([]*User, error) {
    if size > MaxPageSize {
        size = MaxPageSize
    }
    // ...
}

// ❌ Bad
if size > 100 {  // Magic number
    size = 100
}
```

## Architecture Patterns

### 1. Dependency Injection

```go
// ✅ Good: Explicit dependencies
type UserHandler struct {
    service *UserService
    logger  *zerolog.Logger
}

func NewUserHandler(service *UserService, logger *zerolog.Logger) *UserHandler {
    return &UserHandler{
        service: service,
        logger:  logger,
    }
}

// ❌ Bad: Hidden dependencies
type UserHandler struct{}

func (h *UserHandler) CreateUser() {
    service := GetGlobalUserService()  // Global state!
}
```

### 2. Layer Separation

```go
// ✅ Good: Clear layers
Handler → Service → Repository → Database

// ❌ Bad: Mixed responsibilities
Handler → Database  // Skip service layer
```

### 3. Use Aggregator Pattern

```go
// ✅ Good
type Services struct {
    User  *UserService
    Auth  *AuthService
    Email *EmailService
}

// ❌ Bad: Pass individual services everywhere
func NewHandler(user *UserService, auth *AuthService, email *EmailService) {
    // Too many parameters
}
```

### 4. Context Enhancement

```go
// ✅ Good: Enhance context in middleware
c.Set("request_id", uuid.New().String())
c.Set("logger", enhancedLogger)

// Handler uses enhanced context
logger := middleware.GetLogger(c)
logger.Info().Msg("Processing request")  // Includes request_id automatically
```

## Error Handling

### 1. Wrap Errors with Context

```go
// ✅ Good
if err != nil {
    return fmt.Errorf("failed to create user %s: %w", email, err)
}

// ❌ Bad
if err != nil {
    return err  // Lost context
}
```

### 2. Use Custom Error Types

```go
// ✅ Good
return errs.NewNotFoundError("User not found", false, nil)

// ❌ Bad
return errors.New("not found")
```

### 3. Don't Panic in Production Code

```go
// ✅ Good
if cfg == nil {
    return errors.New("config is nil")
}

// ❌ Bad
if cfg == nil {
    panic("config is nil")  // Crashes server!
}
```

**Exception**: Use panic only in init() or for truly unrecoverable errors

### 4. Log Errors Before Returning

```go
// ✅ Good
if err != nil {
    logger.Error().Err(err).Msg("Failed to create user")
    return errs.NewInternalServerError()
}
```

## Database

### 1. Always Use Parameterized Queries

```go
// ✅ Good
db.QueryRow(ctx, "SELECT * FROM users WHERE email = $1", email)

// ❌ Bad: SQL injection!
db.QueryRow(ctx, fmt.Sprintf("SELECT * FROM users WHERE email = '%s'", email))
```

### 2. Use Transactions for Multiple Operations

```go
// ✅ Good
tx, _ := db.Begin(ctx)
defer tx.Rollback(ctx)

tx.Exec(ctx, "INSERT INTO users ...")
tx.Exec(ctx, "INSERT INTO profiles ...")

tx.Commit(ctx)
```

### 3. Set Appropriate Timeouts

```go
// ✅ Good
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()

db.QueryRow(ctx, "SELECT ...")
```

### 4. Use Connection Pooling

```go
// ✅ Good: Configured in config
MaxOpenConns:    25
MaxIdleConns:    5
ConnMaxLifetime: 300
ConnMaxIdleTime: 60
```

### 5. Handle pgx.ErrNoRows

```go
// ✅ Good
err := db.QueryRow(ctx, "SELECT ...").Scan(&user)
if err != nil {
    if errors.Is(err, pgx.ErrNoRows) {
        return nil, errs.NewNotFoundError("User not found", false, nil)
    }
    return nil, err
}
```

## Testing

### 1. Use Table-Driven Tests

```go
// ✅ Good
func TestValidateEmail(t *testing.T) {
    tests := []struct {
        name    string
        email   string
        wantErr bool
    }{
        {"valid email", "user@example.com", false},
        {"invalid email", "invalid", true},
        {"empty email", "", true},
    }
    
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            err := ValidateEmail(tt.email)
            if (err != nil) != tt.wantErr {
                t.Errorf("ValidateEmail() error = %v, wantErr %v", err, tt.wantErr)
            }
        })
    }
}
```

### 2. Use Testcontainers for Integration Tests

```go
// ✅ Good: Real database
testDB := testing.SetupTestDB(t)
defer testDB.Cleanup()

// Test with real database
```

### 3. Mock External Dependencies

```go
// ✅ Good
type MockEmailSender struct{}

func (m *MockEmailSender) SendEmail(to, subject, body string) error {
    return nil
}

// Use in tests
service := NewUserService(&MockEmailSender{})
```

### 4. Test Error Cases

```go
// ✅ Good: Test both success and failure
func TestCreateUser_Success(t *testing.T) { /* ... */ }
func TestCreateUser_DuplicateEmail(t *testing.T) { /* ... */ }
func TestCreateUser_InvalidEmail(t *testing.T) { /* ... */ }
```

## Performance

### 1. Use Connection Pooling

Already configured in this boilerplate ✅

### 2. Use Prepared Statements

pgx automatically uses prepared statements ✅

### 3. Avoid N+1 Queries

```go
// ✅ Good: Single query
SELECT u.*, p.* FROM users u LEFT JOIN profiles p ON u.id = p.user_id

// ❌ Bad: N+1 queries
users := getUsers()
for _, user := range users {
    profile := getProfile(user.ID)  // N queries!
}
```

### 4. Use Indexes

```sql
-- ✅ Good
CREATE INDEX idx_users_email ON users(email);
```

### 5. Cache Expensive Operations

```go
// ✅ Good: Cache in Redis
cachedValue, err := redis.Get(ctx, key).Result()
if err == redis.Nil {
    // Cache miss, fetch from database
    value := fetchFromDB()
    redis.Set(ctx, key, value, 1*time.Hour)
}
```

## Security

### 1. Never Log Sensitive Data

```go
// ✅ Good
logger.Info().Str("email", user.Email).Msg("User created")

// ❌ Bad
logger.Info().Str("password", password).Msg("User created")  // Never log passwords!
```

### 2. Use HTTPS in Production

```bash
# ✅ Good
BOILERPLATE_DATABASE_SSL_MODE=require

# ❌ Bad
BOILERPLATE_DATABASE_SSL_MODE=disable
```

### 3. Validate All Input

```go
// ✅ Good
if err := validate.Struct(input); err != nil {
    return errs.ValidationError(err)
}
```

### 4. Use Rate Limiting

Already configured in this boilerplate ✅

### 5. Set Security Headers

Already configured in this boilerplate ✅

### 6. Use Environment Variables for Secrets

```go
// ✅ Good
apiKey := cfg.Integration.ResendAPIKey

// ❌ Bad
apiKey := "sk_live_1234567890"  // Hardcoded!
```

## Deployment

### 1. Use Environment-Specific Configs

```bash
# Local
BOILERPLATE_PRIMARY_ENV=local
BOILERPLATE_OBSERVABILITY_LOGGING_LEVEL=debug

# Production
BOILERPLATE_PRIMARY_ENV=production
BOILERPLATE_OBSERVABILITY_LOGGING_LEVEL=info
```

### 2. Run Migrations Automatically

Already configured in this boilerplate ✅

### 3. Use Health Checks

```go
// Already implemented
GET /health
```

### 4. Enable Observability

```bash
# New Relic
BOILERPLATE_OBSERVABILITY_NEW_RELIC_LICENSE_KEY=your-key
BOILERPLATE_OBSERVABILITY_NEW_RELIC_APP_LOG_FORWARDING_ENABLED=true
```

### 5. Set Appropriate Timeouts

```bash
BOILERPLATE_SERVER_READ_TIMEOUT=10
BOILERPLATE_SERVER_WRITE_TIMEOUT=10
BOILERPLATE_SERVER_IDLE_TIMEOUT=120
```

### 6. Use Graceful Shutdown

Already implemented in this boilerplate ✅

### 7. Monitor Resource Usage

- CPU usage
- Memory usage
- Database connections
- Redis connections
- Request latency

## Summary

**Key Takeaways**:

✅ **Go Best Practices** - Follow Go idioms
✅ **Clean Architecture** - Separate concerns
✅ **Error Handling** - Wrap errors, use custom types
✅ **Database** - Use parameterized queries, transactions
✅ **Testing** - Table-driven tests, Testcontainers
✅ **Performance** - Connection pooling, caching
✅ **Security** - Validate input, use HTTPS, rate limiting
✅ **Deployment** - Environment configs, health checks, observability

This boilerplate already implements most of these best practices. Follow these patterns when adding new features!
