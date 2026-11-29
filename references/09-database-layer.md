# Database Layer

## Table of Contents
- [Overview](#overview)
- [Database Structure](#database-structure)
- [Connection Management](#connection-management)
- [Connection Pooling](#connection-pooling)
- [Database Tracing](#database-tracing)
- [Migrations](#migrations)
- [Best Practices](#best-practices)

## Overview

The database layer uses **pgx/v5** (PostgreSQL driver) with connection pooling, tracing, and migration support. It's designed for production use with proper error handling and observability.

### Key Features

- ✅ **Connection Pooling** - Efficient connection reuse
- ✅ **New Relic Integration** - Query performance monitoring
- ✅ **Zerolog Integration** - Query logging in development
- ✅ **Multi-Tracer Support** - Chain multiple tracers
- ✅ **Migration Support** - Version-controlled schema changes
- ✅ **Type Safety** - Strong typing with pgx

## Database Structure

```go
// internal/database/database.go
type Database struct {
    Pool *pgxpool.Pool
    log  *zerolog.Logger
}
```

### Why pgx Instead of database/sql?

**Advantages of pgx**:
- PostgreSQL-specific optimizations
- Better performance
- Native PostgreSQL type support
- Built-in connection pooling
- Better error messages
- Prepared statement support

**Trade-off**: Tied to PostgreSQL (acceptable for this use case)

## Connection Management

### Initialization

```go
func New(cfg *config.Config, logger *zerolog.Logger, loggerService *loggerConfig.LoggerService) (*Database, error) {
    // 1. Build connection string
    hostPort := net.JoinHostPort(cfg.Database.Host, strconv.Itoa(cfg.Database.Port))
    encodedPassword := url.QueryEscape(cfg.Database.Password)
    dsn := fmt.Sprintf("postgres://%s:%s@%s/%s?sslmode=%s",
        cfg.Database.User,
        encodedPassword,
        hostPort,
        cfg.Database.Name,
        cfg.Database.SSLMode,
    )
    
    // 2. Parse pool configuration
    pgxPoolConfig, err := pgxpool.ParseConfig(dsn)
    if err != nil {
        return nil, fmt.Errorf("failed to parse pgx pool config: %w", err)
    }
    
    // 3. Add New Relic tracer (production)
    if loggerService != nil && loggerService.GetApplication() != nil {
        pgxPoolConfig.ConnConfig.Tracer = nrpgx5.NewTracer()
    }
    
    // 4. Add local tracer (development)
    if cfg.Primary.Env == "local" {
        globalLevel := logger.GetLevel()
        pgxLogger := loggerConfig.NewPgxLogger(globalLevel)
        
        if pgxPoolConfig.ConnConfig.Tracer != nil {
            // Chain tracers: New Relic + Local
            localTracer := &tracelog.TraceLog{
                Logger:   pgxzero.NewLogger(pgxLogger),
                LogLevel: tracelog.LogLevel(loggerConfig.GetPgxTraceLogLevel(globalLevel)),
            }
            pgxPoolConfig.ConnConfig.Tracer = &multiTracer{
                tracers: []any{pgxPoolConfig.ConnConfig.Tracer, localTracer},
            }
        } else {
            // Only local tracer
            pgxPoolConfig.ConnConfig.Tracer = &tracelog.TraceLog{
                Logger:   pgxzero.NewLogger(pgxLogger),
                LogLevel: tracelog.LogLevel(loggerConfig.GetPgxTraceLogLevel(globalLevel)),
            }
        }
    }
    
    // 5. Create connection pool
    pool, err := pgxpool.NewWithConfig(context.Background(), pgxPoolConfig)
    if err != nil {
        return nil, fmt.Errorf("failed to create pgx pool: %w", err)
    }
    
    // 6. Test connection
    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()
    
    if err = pool.Ping(ctx); err != nil {
        return nil, fmt.Errorf("failed to ping database: %w", err)
    }
    
    logger.Info().Msg("connected to the database")
    
    return &Database{
        Pool: pool,
        log:  logger,
    }, nil
}
```

### Connection String

```
postgres://user:password@host:port/database?sslmode=mode
```

**Components**:
- **user**: Database user
- **password**: URL-encoded password
- **host:port**: Database address
- **database**: Database name
- **sslmode**: SSL configuration

**Why URL-encode password?**
- Passwords may contain special characters
- Prevents parsing errors
- Secure handling

### SSL Modes

- **disable**: No SSL (development only)
- **require**: SSL required, no verification
- **verify-ca**: Verify certificate authority
- **verify-full**: Full certificate verification

**Production**: Use `require` or higher

## Connection Pooling

### Pool Configuration

```go
// From environment variables
MaxOpenConns:    25  // Maximum open connections
MaxIdleConns:    5   // Maximum idle connections
ConnMaxLifetime: 300 // 5 minutes
ConnMaxIdleTime: 60  // 1 minute
```

### Why Connection Pooling?

**Without Pooling**:
- Create new connection for each query
- Slow (connection overhead)
- Resource intensive
- Database overload

**With Pooling**:
- Reuse existing connections
- Fast (no connection overhead)
- Efficient resource usage
- Controlled database load

### Pool Settings Explained

#### MaxOpenConns (25)

**Purpose**: Maximum number of open connections to database

**Why 25?**
- Prevents overwhelming database
- Balances performance and resources
- Typical for single instance

**Calculation**:
```
MaxOpenConns = (Available DB Connections) / (Number of App Instances)
```

**Example**:
- Database supports 100 connections
- Running 4 app instances
- MaxOpenConns = 100 / 4 = 25

#### MaxIdleConns (5)

**Purpose**: Maximum number of idle connections in pool

**Why 5?**
- Keeps connections ready for reuse
- Not too many (wastes resources)
- Not too few (creates new connections often)

**Rule of Thumb**:
```
MaxIdleConns = MaxOpenConns / 5
```

#### ConnMaxLifetime (300 seconds)

**Purpose**: Maximum lifetime of a connection

**Why 5 minutes?**
- Prevents stale connections
- Handles database restarts gracefully
- Balances connection reuse and freshness

**Too Short**: Frequent reconnections
**Too Long**: Stale connections

#### ConnMaxIdleTime (60 seconds)

**Purpose**: Maximum idle time before closing connection

**Why 1 minute?**
- Cleans up unused connections
- Frees database resources
- Handles traffic spikes

**Too Short**: Frequent reconnections during low traffic
**Too Long**: Wastes database resources

### Pool Behavior

```
Request arrives
  ↓
Pool has idle connection? → Yes → Reuse connection
  ↓ No
Pool below MaxOpenConns? → Yes → Create new connection
  ↓ No
Wait for available connection (with timeout)
```

## Database Tracing

### Multi-Tracer Pattern

```go
type multiTracer struct {
    tracers []any
}

func (mt *multiTracer) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
    for _, tracer := range mt.tracers {
        if t, ok := tracer.(interface {
            TraceQueryStart(context.Context, *pgx.Conn, pgx.TraceQueryStartData) context.Context
        }); ok {
            ctx = t.TraceQueryStart(ctx, conn, data)
        }
    }
    return ctx
}

func (mt *multiTracer) TraceQueryEnd(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryEndData) {
    for _, tracer := range mt.tracers {
        if t, ok := tracer.(interface {
            TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData)
        }); ok {
            t.TraceQueryEnd(ctx, conn, data)
        }
    }
}
```

**Why multi-tracer?**
- Support both New Relic (production) and local logging (development)
- Chain multiple tracers
- Flexible tracing setup

### New Relic Tracer (Production)

```go
if loggerService != nil && loggerService.GetApplication() != nil {
    pgxPoolConfig.ConnConfig.Tracer = nrpgx5.NewTracer()
}
```

**What it tracks**:
- Query execution time
- Slow queries
- Query patterns
- Database performance

**Benefits**:
- APM integration
- Performance insights
- Slow query detection
- Database bottleneck identification

### Local Tracer (Development)

```go
if cfg.Primary.Env == "local" {
    localTracer := &tracelog.TraceLog{
        Logger:   pgxzero.NewLogger(pgxLogger),
        LogLevel: tracelog.LogLevel(loggerConfig.GetPgxTraceLogLevel(globalLevel)),
    }
}
```

**What it logs**:
- SQL queries
- Query parameters
- Execution time
- Errors

**Log Levels**:
- **trace**: All queries
- **debug**: Slow queries only
- **info**: Errors only

**Example Log**:
```json
{
  "level": "debug",
  "sql": "SELECT * FROM users WHERE id = $1",
  "args": ["user-123"],
  "time": "15.2ms",
  "msg": "Query"
}
```

## Migrations

### Migration Structure

```
internal/database/migrations/
└── 001_setup.sql
```

### Migration File Format

```sql
-- 001_setup.sql
---- create above / drop below ----

-- Create tables, indexes, etc.
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(255) NOT NULL UNIQUE,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

---- create above / drop below ----

-- Rollback: drop tables, indexes, etc.
DROP TABLE users;
```

**Format**:
- **Above separator**: Forward migration (apply)
- **Below separator**: Rollback migration (undo)

### Migration Runner

```go
// internal/database/migrator.go
func Migrate(ctx context.Context, logger *zerolog.Logger, cfg *config.Config) error {
    // 1. Build connection string
    connString := fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=%s",
        cfg.Database.User,
        url.QueryEscape(cfg.Database.Password),
        cfg.Database.Host,
        cfg.Database.Port,
        cfg.Database.Name,
        cfg.Database.SSLMode,
    )
    
    // 2. Connect to database
    conn, err := pgx.Connect(ctx, connString)
    if err != nil {
        return fmt.Errorf("failed to connect to database: %w", err)
    }
    defer conn.Close(ctx)
    
    // 3. Create migrator
    migrator, err := tern.NewMigrator(ctx, conn, "schema_version")
    if err != nil {
        return fmt.Errorf("failed to create migrator: %w", err)
    }
    
    // 4. Load migrations
    if err := migrator.LoadMigrations("internal/database/migrations"); err != nil {
        return fmt.Errorf("failed to load migrations: %w", err)
    }
    
    // 5. Run migrations
    if err := migrator.Migrate(ctx); err != nil {
        return fmt.Errorf("failed to run migrations: %w", err)
    }
    
    logger.Info().
        Int32("version", migrator.GetCurrentVersion(ctx)).
        Msg("database migrations completed")
    
    return nil
}
```

### Migration Execution

**When migrations run**:
- Automatically in non-local environments
- Manually in local environment (via `task migrations:up`)

**Why skip in local?**
- Developers control migration timing
- Faster iteration
- Test migrations before applying

**Why automatic in production?**
- Consistent deployment
- No manual steps
- Atomic with code deployment

### Migration Commands

```bash
# Apply migrations
task migrations:up

# Rollback last migration
task migrations:down

# Create new migration
task migrations:new NAME=add_users_table
```

## Best Practices

### 1. Always Use Context

```go
// ✅ Good: Use context for cancellation
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()

rows, err := db.Pool.Query(ctx, "SELECT * FROM users")
```

**Why?**
- Query cancellation
- Timeout enforcement
- Request tracing

### 2. Use Prepared Statements

```go
// ✅ Good: Parameterized query
db.Pool.QueryRow(ctx, "SELECT * FROM users WHERE id = $1", userID)

// ❌ Bad: String concatenation (SQL injection!)
db.Pool.QueryRow(ctx, "SELECT * FROM users WHERE id = '" + userID + "'")
```

### 3. Handle Errors Properly

```go
row := db.Pool.QueryRow(ctx, "SELECT * FROM users WHERE id = $1", id)

var user User
err := row.Scan(&user.ID, &user.Email)
if err != nil {
    if errors.Is(err, pgx.ErrNoRows) {
        return nil, errs.NewNotFoundError("User not found", false, nil)
    }
    return nil, fmt.Errorf("failed to scan user: %w", err)
}
```

### 4. Use Transactions for Multiple Operations

```go
tx, err := db.Pool.Begin(ctx)
if err != nil {
    return err
}
defer tx.Rollback(ctx)

// Multiple operations
_, err = tx.Exec(ctx, "INSERT INTO users ...")
_, err = tx.Exec(ctx, "INSERT INTO profiles ...")

// Commit if all successful
return tx.Commit(ctx)
```

### 5. Close Connections Properly

```go
func (db *Database) Close() error {
    db.log.Info().Msg("closing database connection pool")
    db.Pool.Close()
    return nil
}
```

### 6. Monitor Connection Pool

```go
stats := db.Pool.Stat()
logger.Info().
    Int32("total_conns", stats.TotalConns()).
    Int32("idle_conns", stats.IdleConns()).
    Int32("acquired_conns", stats.AcquiredConns()).
    Msg("connection pool stats")
```

### 7. Use Migrations for Schema Changes

**Never**:
- Manually modify production database
- Run SQL scripts directly

**Always**:
- Create migration files
- Test migrations locally
- Review migrations in PR
- Let deployment run migrations

## Summary

The database layer provides:

✅ **Connection pooling** - Efficient connection reuse
✅ **Tracing** - Query performance monitoring
✅ **Type safety** - Strong typing with pgx
✅ **Migrations** - Version-controlled schema
✅ **Production-ready** - Proper error handling, timeouts
✅ **Observability** - New Relic integration, logging

**Key Takeaways**:
1. Use pgx for PostgreSQL
2. Configure connection pooling properly
3. Use context for all queries
4. Parameterize queries (prevent SQL injection)
5. Use migrations for schema changes
6. Monitor connection pool stats
7. Handle errors appropriately
