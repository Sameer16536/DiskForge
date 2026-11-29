# Repository Layer

## Table of Contents
- [Overview](#overview)
- [Repository Pattern](#repository-pattern)
- [Database Operations](#database-operations)
- [Query Patterns](#query-patterns)
- [Best Practices](#best-practices)

## Overview

The repository layer provides **data access abstraction**, isolating database operations from business logic. It's the only layer that should contain SQL queries.

## Repository Pattern

### Repository Structure

```go
type UserRepository struct {
    server *server.Server
}

func NewUserRepository(s *server.Server) *UserRepository {
    return &UserRepository{
        server: s,
    }
}
```

### Repository Aggregator

```go
// internal/repository/repositories.go
type Repositories struct {
    User  *UserRepository
    Order *OrderRepository
}

func NewRepositories(s *server.Server) *Repositories {
    return &Repositories{
        User:  NewUserRepository(s),
        Order: NewOrderRepository(s),
    }
}
```

## Database Operations

### Create

```go
func (r *UserRepository) Create(ctx context.Context, email, password string) (*User, error) {
    query := `
        INSERT INTO users (email, password, created_at, updated_at)
        VALUES ($1, $2, NOW(), NOW())
        RETURNING id, email, created_at, updated_at
    `
    
    var user User
    err := r.server.DB.Pool.QueryRow(ctx, query, email, password).Scan(
        &user.ID,
        &user.Email,
        &user.CreatedAt,
        &user.UpdatedAt,
    )
    
    if err != nil {
        return nil, fmt.Errorf("failed to create user: %w", err)
    }
    
    return &user, nil
}
```

### Read

```go
func (r *UserRepository) FindByID(ctx context.Context, id string) (*User, error) {
    query := `SELECT id, email, created_at, updated_at FROM users WHERE id = $1`
    
    var user User
    err := r.server.DB.Pool.QueryRow(ctx, query, id).Scan(
        &user.ID,
        &user.Email,
        &user.CreatedAt,
        &user.UpdatedAt,
    )
    
    if err != nil {
        if errors.Is(err, pgx.ErrNoRows) {
            return nil, nil
        }
        return nil, fmt.Errorf("failed to find user: %w", err)
    }
    
    return &user, nil
}
```

### Update

```go
func (r *UserRepository) Update(ctx context.Context, id string, updates map[string]interface{}) error {
    query := `
        UPDATE users
        SET email = $1, updated_at = NOW()
        WHERE id = $2
    `
    
    _, err := r.server.DB.Pool.Exec(ctx, query, updates["email"], id)
    return err
}
```

### Delete

```go
func (r *UserRepository) Delete(ctx context.Context, id string) error {
    query := `DELETE FROM users WHERE id = $1`
    
    _, err := r.server.DB.Pool.Exec(ctx, query, id)
    return err
}
```

## Query Patterns

### List with Pagination

```go
func (r *UserRepository) List(ctx context.Context, limit, offset int) ([]*User, error) {
    query := `
        SELECT id, email, created_at, updated_at
        FROM users
        ORDER BY created_at DESC
        LIMIT $1 OFFSET $2
    `
    
    rows, err := r.server.DB.Pool.Query(ctx, query, limit, offset)
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    
    var users []*User
    for rows.Next() {
        var user User
        if err := rows.Scan(&user.ID, &user.Email, &user.CreatedAt, &user.UpdatedAt); err != nil {
            return nil, err
        }
        users = append(users, &user)
    }
    
    return users, rows.Err()
}
```

### Transaction Support

```go
func (r *UserRepository) CreateWithTx(ctx context.Context, tx pgx.Tx, email, password string) (*User, error) {
    query := `INSERT INTO users (email, password) VALUES ($1, $2) RETURNING id, email`
    
    var user User
    err := tx.QueryRow(ctx, query, email, password).Scan(&user.ID, &user.Email)
    
    return &user, err
}
```

## Best Practices

### 1. Use Parameterized Queries

```go
// ✅ Good
query := "SELECT * FROM users WHERE email = $1"
db.QueryRow(ctx, query, email)

// ❌ Bad: SQL injection!
query := fmt.Sprintf("SELECT * FROM users WHERE email = '%s'", email)
```

### 2. Handle pgx.ErrNoRows

```go
// ✅ Good
if errors.Is(err, pgx.ErrNoRows) {
    return nil, nil  // Not found
}

// ❌ Bad
return nil, err  // Exposes database error
```

### 3. Use Transactions for Multi-Step Operations

```go
// ✅ Good: Transaction support
func (r *UserRepository) CreateWithTx(ctx context.Context, tx pgx.Tx, ...) (*User, error)

// ❌ Bad: No transaction support
func (r *UserRepository) Create(ctx context.Context, ...) (*User, error)
```

## Summary

The repository layer provides:

✅ **Data access abstraction** - Hide SQL details
✅ **Type safety** - Strongly typed queries
✅ **Transaction support** - ACID guarantees
✅ **Error handling** - Convert database errors

**Key Takeaways**:
1. Repositories only contain data access code
2. Use parameterized queries
3. Handle pgx.ErrNoRows properly
4. Support transactions
5. Return domain models
