# Testing Infrastructure

## Table of Contents
- [Overview](#overview)
- [Test Database Setup](#test-database-setup)
- [Test Server](#test-server)
- [Testing Patterns](#testing-patterns)
- [Best Practices](#best-practices)

## Overview

This boilerplate uses **Testcontainers** for integration tests with real PostgreSQL databases, providing high confidence in database operations.

## Test Database Setup

### Testcontainers Setup

```go
// internal/testing/container.go
func SetupTestDB(t *testing.T) *TestDB {
    ctx := context.Background()
    
    // 1. Start PostgreSQL container
    postgresContainer, err := postgres.Run(ctx,
        "postgres:16-alpine",
        postgres.WithDatabase("testdb"),
        postgres.WithUsername("postgres"),
        postgres.WithPassword("postgres"),
        testcontainers.WithWaitStrategy(
            wait.ForLog("database system is ready to accept connections").
                WithOccurrence(2).
                WithStartupTimeout(5*time.Second)),
    )
    require.NoError(t, err)
    
    // 2. Get connection string
    connStr, err := postgresContainer.ConnectionString(ctx, "sslmode=disable")
    require.NoError(t, err)
    
    // 3. Create connection pool
    poolConfig, _ := pgxpool.ParseConfig(connStr)
    pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
    require.NoError(t, err)
    
    // 4. Run migrations
    // ...
    
    // 5. Cleanup on test end
    t.Cleanup(func() {
        pool.Close()
        postgresContainer.Terminate(ctx)
    })
    
    return &TestDB{
        Pool:      pool,
        Container: postgresContainer,
        Config:    cfg,
    }
}
```

### Why Testcontainers?

**Benefits**:
- ✅ Real database (not mocks)
- ✅ Isolated test environment
- ✅ Reproducible tests
- ✅ Tests actual SQL queries
- ✅ Catches integration issues

**Trade-offs**:
- ⚠️ Slower than unit tests
- ⚠️ Requires Docker

## Test Server

### Creating Test Server

```go
// internal/testing/server.go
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

### Why Test Server?

- Simplified server for tests
- No Redis/Jobs needed
- Faster test execution
- Isolated environment

## Testing Patterns

### Table-Driven Tests

```go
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

### Transaction Rollback

```go
// internal/testing/transaction.go
func RunInTransaction(t *testing.T, db *TestDB, fn func(tx pgx.Tx)) {
    ctx := context.Background()
    
    tx, err := db.Pool.Begin(ctx)
    require.NoError(t, err)
    
    defer tx.Rollback(ctx)
    
    fn(tx)
}
```

**Why rollback?**
- Clean state between tests
- No test pollution
- Fast cleanup

### Integration Test Example

```go
func TestUserRepository_Create(t *testing.T) {
    // Setup
    testDB := testing.SetupTestDB(t)
    defer testDB.Cleanup()
    
    logger := zerolog.New(os.Stderr)
    srv := testing.CreateTestServer(&logger, testDB)
    
    repo := repository.NewUserRepository(srv)
    
    // Test
    user, err := repo.Create(context.Background(), "test@example.com", "password123")
    
    // Assert
    require.NoError(t, err)
    assert.NotEmpty(t, user.ID)
    assert.Equal(t, "test@example.com", user.Email)
}
```

## Best Practices

### 1. Use Testcontainers for Integration Tests

```go
// ✅ Good: Real database
testDB := testing.SetupTestDB(t)

// ❌ Bad: Mocked database
mockDB := &MockDB{}
```

### 2. Test Both Success and Failure Cases

```go
func TestCreateUser_Success(t *testing.T) { /* ... */ }
func TestCreateUser_DuplicateEmail(t *testing.T) { /* ... */ }
func TestCreateUser_InvalidEmail(t *testing.T) { /* ... */ }
```

### 3. Use Table-Driven Tests

```go
tests := []struct {
    name string
    input string
    want string
}{
    // Test cases...
}
```

### 4. Clean Up Resources

```go
t.Cleanup(func() {
    pool.Close()
    container.Terminate(ctx)
})
```

### 5. Use Assertions

```go
// ✅ Good: Clear assertions
require.NoError(t, err)
assert.Equal(t, expected, actual)

// ❌ Bad: Manual checks
if err != nil {
    t.Fatal(err)
}
```

## Summary

The testing infrastructure provides:

✅ **Real database tests** - Testcontainers
✅ **Isolated environment** - Clean state
✅ **Transaction rollback** - Fast cleanup
✅ **Test utilities** - Helpers and assertions
✅ **High confidence** - Tests actual SQL

**Key Takeaways**:
1. Use Testcontainers for integration tests
2. Test both success and failure cases
3. Use table-driven tests
4. Clean up resources
5. Use assertions for clarity
