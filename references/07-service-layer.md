# Service Layer

## Table of Contents
- [Overview](#overview)
- [Service Pattern](#service-pattern)
- [Business Logic](#business-logic)
- [Transaction Management](#transaction-management)
- [External Service Integration](#external-service-integration)
- [Best Practices](#best-practices)

## Overview

The service layer contains **business logic** and orchestrates operations across multiple repositories and external services. It's the core of your application's domain logic.

## Service Pattern

### Service Structure

```go
// internal/service/auth.go
type AuthService struct {
    server *server.Server
}

func NewAuthService(s *server.Server) *AuthService {
    return &AuthService{
        server: s,
    }
}
```

### Service Aggregator

```go
// internal/service/services.go
type Services struct {
    Auth *AuthService
    Job  *job.JobService
}

func NewServices(s *server.Server, repos *repository.Repositories) (*Services, error) {
    authService := NewAuthService(s)
    
    return &Services{
        Job:  s.Job,
        Auth: authService,
    }, nil
}
```

## Business Logic

### Service Responsibilities

**Services should**:
- ✅ Implement business rules
- ✅ Orchestrate multiple repositories
- ✅ Manage transactions
- ✅ Call external services
- ✅ Validate business rules
- ✅ Transform data

**Services should NOT**:
- ❌ Know about HTTP (no echo.Context)
- ❌ Format HTTP responses
- ❌ Parse HTTP requests
- ❌ Contain SQL queries

### Example Service Method

```go
func (s *UserService) CreateUser(ctx context.Context, input CreateUserInput) (*User, error) {
    // 1. Validate business rules
    if err := s.validateUserCreation(input); err != nil {
        return nil, err
    }
    
    // 2. Hash password
    hashedPassword, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
    if err != nil {
        return nil, fmt.Errorf("failed to hash password: %w", err)
    }
    
    // 3. Create user via repository
    user, err := s.repos.User.Create(ctx, input.Email, string(hashedPassword))
    if err != nil {
        return nil, err
    }
    
    // 4. Send welcome email (async)
    s.sendWelcomeEmail(user)
    
    // 5. Log event
    s.server.Logger.Info().
        Str("user_id", user.ID).
        Str("email", user.Email).
        Msg("User created successfully")
    
    return user, nil
}
```

## Transaction Management

### Using Transactions

```go
func (s *OrderService) CreateOrder(ctx context.Context, input CreateOrderInput) (*Order, error) {
    // Start transaction
    tx, err := s.server.DB.Pool.Begin(ctx)
    if err != nil {
        return nil, fmt.Errorf("failed to begin transaction: %w", err)
    }
    defer tx.Rollback(ctx)
    
    // 1. Create order
    order, err := s.repos.Order.CreateWithTx(ctx, tx, input)
    if err != nil {
        return nil, err
    }
    
    // 2. Create order items
    for _, item := range input.Items {
        if err := s.repos.OrderItem.CreateWithTx(ctx, tx, order.ID, item); err != nil {
            return nil, err
        }
    }
    
    // 3. Update inventory
    if err := s.repos.Inventory.DecrementWithTx(ctx, tx, input.Items); err != nil {
        return nil, err
    }
    
    // Commit transaction
    if err := tx.Commit(ctx); err != nil {
        return nil, fmt.Errorf("failed to commit transaction: %w", err)
    }
    
    return order, nil
}
```

**Why transactions?**
- Atomicity: All or nothing
- Consistency: Data remains valid
- Isolation: Concurrent operations don't interfere
- Durability: Changes are permanent

## External Service Integration

### Calling External Services

```go
func (s *UserService) sendWelcomeEmail(user *User) {
    payload := job.WelcomeEmailPayload{
        UserID:    user.ID,
        Email:     user.Email,
        FirstName: user.FirstName,
    }
    
    payloadBytes, _ := json.Marshal(payload)
    task := asynq.NewTask(job.TaskWelcome, payloadBytes)
    
    _, err := s.server.Job.Client.Enqueue(task)
    if err != nil {
        s.server.Logger.Error().
            Err(err).
            Str("user_id", user.ID).
            Msg("Failed to enqueue welcome email")
    }
}
```

## Best Practices

### 1. Keep Services Focused

```go
// ✅ Good: Single responsibility
type UserService struct {
    server *server.Server
    repos  *repository.Repositories
}

func (s *UserService) CreateUser(...) (*User, error) { }
func (s *UserService) UpdateUser(...) (*User, error) { }
func (s *UserService) DeleteUser(...) error { }

// ❌ Bad: Too many responsibilities
type MegaService struct {
    // Handles users, orders, payments, emails...
}
```

### 2. Use Context

```go
// ✅ Good
func (s *UserService) GetUser(ctx context.Context, id string) (*User, error) {
    return s.repos.User.FindByID(ctx, id)
}

// ❌ Bad
func (s *UserService) GetUser(id string) (*User, error) {
    return s.repos.User.FindByID(context.Background(), id)
}
```

### 3. Return Domain Errors

```go
// ✅ Good
if user == nil {
    return nil, errs.NewNotFoundError("User not found", false, nil)
}

// ❌ Bad
if user == nil {
    return nil, errors.New("not found")
}
```

### 4. Log Important Events

```go
s.server.Logger.Info().
    Str("user_id", user.ID).
    Msg("User created successfully")
```

## Summary

The service layer provides:

✅ **Business logic** - Core domain operations
✅ **Orchestration** - Coordinate multiple repositories
✅ **Transaction management** - ACID guarantees
✅ **External integration** - Call external services
✅ **Validation** - Business rule enforcement

**Key Takeaways**:
1. Services contain business logic
2. No HTTP knowledge in services
3. Use transactions for multi-step operations
4. Return domain errors
5. Log important events
