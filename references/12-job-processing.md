# Background Job Processing

## Table of Contents
- [Overview](#overview)
- [Job Service Architecture](#job-service-architecture)
- [Queue Configuration](#queue-configuration)
- [Task Definition](#task-definition)
- [Task Handlers](#task-handlers)
- [Enqueueing Jobs](#enqueueing-jobs)
- [Best Practices](#best-practices)

## Overview

This application uses **Asynq** (Redis-based) for background job processing. Asynq provides reliable, distributed task processing with automatic retries, priority queues, and scheduled tasks.

### Key Features

- ✅ **Reliable** - Redis persistence
- ✅ **Automatic retries** - Configurable retry logic
- ✅ **Priority queues** - Critical, default, low
- ✅ **Scheduled tasks** - Run at specific times
- ✅ **Monitoring** - Web UI available
- ✅ **Low latency** - Fast task processing

## Job Service Architecture

### JobService Structure

```go
// internal/lib/job/job.go
type JobService struct {
    Client *asynq.Client
    server *asynq.Server
    logger *zerolog.Logger
}
```

**Components**:
- **Client**: Enqueue tasks
- **Server**: Process tasks
- **Logger**: Structured logging

### Initialization

```go
func NewJobService(logger *zerolog.Logger, cfg *config.Config) *JobService {
    redisAddr := cfg.Redis.Address
    
    // Create client for enqueueing tasks
    client := asynq.NewClient(asynq.RedisClientOpt{
        Addr: redisAddr,
    })
    
    // Create server for processing tasks
    server := asynq.NewServer(
        asynq.RedisClientOpt{Addr: redisAddr},
        asynq.Config{
            Concurrency: 10,
            Queues: map[string]int{
                "critical": 6, // 60% of workers
                "default":  3, // 30% of workers
                "low":      1, // 10% of workers
            },
        },
    )
    
    return &JobService{
        Client: client,
        server: server,
        logger: logger,
    }
}
```

## Queue Configuration

### Queue Priorities

```go
Queues: map[string]int{
    "critical": 6,  // High priority
    "default":  3,  // Normal priority
    "low":      1,  // Low priority
}
```

**How it works**:
- Total workers: 10 (concurrency)
- Critical queue: 6 workers (60%)
- Default queue: 3 workers (30%)
- Low queue: 1 worker (10%)

**Why this distribution?**
- Critical tasks processed first
- Default tasks get fair share
- Low priority tasks don't block others

### Queue Selection

```go
// Critical: Important emails, time-sensitive tasks
asynq.Queue("critical")

// Default: Regular emails, notifications
asynq.Queue("default")

// Low: Cleanup, analytics, non-urgent tasks
asynq.Queue("low")
```

## Task Definition

### Task Types

```go
// internal/lib/job/email_tasks.go
const (
    TaskWelcome = "email:welcome"
    // Add more task types here
)
```

**Naming Convention**: `category:action`

**Examples**:
- `email:welcome` - Send welcome email
- `email:reset_password` - Send password reset
- `analytics:track_event` - Track analytics event
- `cleanup:old_sessions` - Clean up old sessions

### Task Payload

```go
type WelcomeEmailPayload struct {
    UserID    string `json:"user_id"`
    Email     string `json:"email"`
    FirstName string `json:"first_name"`
}
```

**Why JSON payload?**
- Serializable
- Type-safe
- Easy to debug
- Version-able

## Task Handlers

### Handler Registration

```go
func (j *JobService) Start() error {
    // Create multiplexer
    mux := asynq.NewServeMux()
    
    // Register handlers
    mux.HandleFunc(TaskWelcome, j.handleWelcomeEmailTask)
    // Register more handlers...
    
    // Start server
    j.logger.Info().Msg("Starting background job server")
    if err := j.server.Start(mux); err != nil {
        return err
    }
    
    return nil
}
```

### Handler Implementation

```go
func (j *JobService) handleWelcomeEmailTask(ctx context.Context, t *asynq.Task) error {
    // 1. Parse payload
    var payload WelcomeEmailPayload
    if err := json.Unmarshal(t.Payload(), &payload); err != nil {
        j.logger.Error().Err(err).Msg("Failed to unmarshal welcome email payload")
        return fmt.Errorf("failed to unmarshal payload: %w", err)
    }
    
    // 2. Log task start
    j.logger.Info().
        Str("user_id", payload.UserID).
        Str("email", payload.Email).
        Msg("Processing welcome email task")
    
    // 3. Perform task (send email)
    // ... email sending logic ...
    
    // 4. Log completion
    j.logger.Info().
        Str("user_id", payload.UserID).
        Msg("Welcome email sent successfully")
    
    return nil
}
```

**Handler Pattern**:
1. Parse payload
2. Log task start
3. Perform task
4. Log completion
5. Return error if failed (triggers retry)

## Enqueueing Jobs

### Basic Enqueue

```go
// Create payload
payload := WelcomeEmailPayload{
    UserID:    user.ID,
    Email:     user.Email,
    FirstName: user.FirstName,
}

// Marshal to JSON
payloadBytes, err := json.Marshal(payload)
if err != nil {
    return fmt.Errorf("failed to marshal payload: %w", err)
}

// Create task
task := asynq.NewTask(TaskWelcome, payloadBytes)

// Enqueue task
info, err := jobService.Client.Enqueue(task)
if err != nil {
    return fmt.Errorf("failed to enqueue task: %w", err)
}

logger.Info().
    Str("task_id", info.ID).
    Str("queue", info.Queue).
    Msg("Task enqueued")
```

### Enqueue with Options

```go
task := asynq.NewTask(TaskWelcome, payloadBytes)

info, err := jobService.Client.Enqueue(
    task,
    // Queue selection
    asynq.Queue("critical"),
    
    // Max retries
    asynq.MaxRetry(3),
    
    // Retry delay
    asynq.Timeout(5*time.Minute),
    
    // Process after delay
    asynq.ProcessIn(10*time.Second),
)
```

### Enqueue Options

#### Queue Selection

```go
asynq.Queue("critical")  // High priority
asynq.Queue("default")   // Normal priority
asynq.Queue("low")       // Low priority
```

#### Max Retries

```go
asynq.MaxRetry(3)  // Retry up to 3 times
asynq.MaxRetry(0)  // No retries
```

**Default**: 25 retries with exponential backoff

#### Timeout

```go
asynq.Timeout(5*time.Minute)  // Task must complete in 5 minutes
```

**Why timeout?**
- Prevents stuck tasks
- Frees up workers
- Triggers retry

#### Scheduled Tasks

```go
// Process in 10 seconds
asynq.ProcessIn(10*time.Second)

// Process at specific time
asynq.ProcessAt(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
```

**Use cases**:
- Delayed notifications
- Scheduled reports
- Reminder emails

#### Unique Tasks

```go
asynq.Unique(24*time.Hour)  // Only one instance per 24 hours
```

**Use cases**:
- Daily reports
- Prevent duplicate processing
- Idempotent operations

## Best Practices

### 1. Keep Tasks Small and Focused

```go
// ✅ Good: Single responsibility
func handleSendEmail(ctx context.Context, t *asynq.Task) error {
    // Only send email
}

// ❌ Bad: Multiple responsibilities
func handleUserSignup(ctx context.Context, t *asynq.Task) error {
    // Send email + create profile + send analytics + ...
}
```

**Why?**
- Easier to retry
- Better error handling
- Clearer logs

### 2. Make Tasks Idempotent

```go
// ✅ Good: Check if already processed
func handleTask(ctx context.Context, t *asynq.Task) error {
    if alreadyProcessed(payload.ID) {
        return nil  // Skip
    }
    
    // Process task
    // Mark as processed
}
```

**Why?**
- Safe to retry
- Handles duplicates
- Prevents double-processing

### 3. Use Appropriate Queues

```go
// ✅ Good: Critical for important tasks
jobService.Client.Enqueue(task, asynq.Queue("critical"))

// ✅ Good: Low for cleanup tasks
jobService.Client.Enqueue(task, asynq.Queue("low"))
```

### 4. Log Task Progress

```go
func handleTask(ctx context.Context, t *asynq.Task) error {
    logger.Info().Msg("Task started")
    
    // ... process ...
    
    logger.Info().Msg("Task completed")
    return nil
}
```

**Why?**
- Debug issues
- Monitor progress
- Track performance

### 5. Handle Errors Properly

```go
func handleTask(ctx context.Context, t *asynq.Task) error {
    if err := doSomething(); err != nil {
        // Log error
        logger.Error().Err(err).Msg("Task failed")
        
        // Return error to trigger retry
        return fmt.Errorf("failed to do something: %w", err)
    }
    
    return nil
}
```

**Error Handling**:
- Return error → Task retried
- Return nil → Task completed
- Panic → Task failed (no retry)

### 6. Use Context for Cancellation

```go
func handleTask(ctx context.Context, t *asynq.Task) error {
    select {
    case <-ctx.Done():
        return ctx.Err()  // Task cancelled
    default:
        // Process task
    }
    
    return nil
}
```

**Why?**
- Graceful shutdown
- Timeout handling
- Resource cleanup

### 7. Set Appropriate Timeouts

```go
// Short timeout for quick tasks
asynq.Timeout(30*time.Second)

// Long timeout for heavy tasks
asynq.Timeout(10*time.Minute)
```

### 8. Monitor Task Queues

Asynq provides a web UI for monitoring:

```bash
# Install asynqmon
go install github.com/hibiken/asynqmon@latest

# Run monitoring UI
asynqmon --redis-addr=localhost:6379
```

**Monitor**:
- Queue sizes
- Task success/failure rates
- Processing times
- Retry counts

## Example: Welcome Email Task

### Complete Flow

```go
// 1. Define task type
const TaskWelcome = "email:welcome"

// 2. Define payload
type WelcomeEmailPayload struct {
    UserID    string `json:"user_id"`
    Email     string `json:"email"`
    FirstName string `json:"first_name"`
}

// 3. Register handler
func (j *JobService) InitHandlers(cfg *config.Config, logger *zerolog.Logger) {
    j.emailClient = email.NewClient(cfg, logger)
}

func (j *JobService) Start() error {
    mux := asynq.NewServeMux()
    mux.HandleFunc(TaskWelcome, j.handleWelcomeEmailTask)
    return j.server.Start(mux)
}

// 4. Implement handler
func (j *JobService) handleWelcomeEmailTask(ctx context.Context, t *asynq.Task) error {
    var payload WelcomeEmailPayload
    if err := json.Unmarshal(t.Payload(), &payload); err != nil {
        return fmt.Errorf("unmarshal failed: %w", err)
    }
    
    // Send email
    err := j.emailClient.SendEmail(
        payload.Email,
        "Welcome!",
        email.TemplateWelcome,
        map[string]string{
            "first_name": payload.FirstName,
        },
    )
    
    if err != nil {
        return fmt.Errorf("send email failed: %w", err)
    }
    
    return nil
}

// 5. Enqueue task
func SendWelcomeEmail(jobService *job.JobService, user *User) error {
    payload := WelcomeEmailPayload{
        UserID:    user.ID,
        Email:     user.Email,
        FirstName: user.FirstName,
    }
    
    payloadBytes, _ := json.Marshal(payload)
    task := asynq.NewTask(TaskWelcome, payloadBytes)
    
    _, err := jobService.Client.Enqueue(
        task,
        asynq.Queue("default"),
        asynq.MaxRetry(3),
    )
    
    return err
}
```

## Summary

The job processing system provides:

✅ **Reliable** - Redis persistence
✅ **Automatic retries** - Configurable retry logic
✅ **Priority queues** - Critical, default, low
✅ **Scheduled tasks** - Process at specific times
✅ **Monitoring** - Web UI for observability
✅ **Type-safe** - Structured payloads

**Key Takeaways**:
1. Use Asynq for background jobs
2. Keep tasks small and focused
3. Make tasks idempotent
4. Use appropriate queues
5. Log task progress
6. Handle errors properly
7. Set appropriate timeouts
8. Monitor task queues
