# Observability & Logging

## Table of Contents
- [Overview](#overview)
- [Logging with Zerolog](#logging-with-zerolog)
- [New Relic Integration](#new-relic-integration)
- [Distributed Tracing](#distributed-tracing)
- [Metrics](#metrics)
- [Best Practices](#best-practices)

## Overview

This application uses **Zerolog** for structured logging and **New Relic** for APM (Application Performance Monitoring), providing comprehensive observability.

## Logging with Zerolog

### Logger Configuration

```go
// internal/logger/logger.go
func NewLoggerWithService(cfg *config.ObservabilityConfig, service *LoggerService) *zerolog.Logger {
    var output io.Writer = os.Stderr
    
    // Console output for local development
    if cfg.Logging.Format == "console" {
        output = zerolog.ConsoleWriter{
            Out:        os.Stderr,
            TimeFormat: time.RFC3339,
        }
    }
    
    // Parse log level
    level, _ := zerolog.ParseLevel(cfg.Logging.Level)
    zerolog.SetGlobalLevel(level)
    
    // Create logger
    logger := zerolog.New(output).
        With().
        Timestamp().
        Caller().
        Logger()
    
    return &logger
}
```

### Log Levels

- **trace**: Most verbose
- **debug**: Development debugging
- **info**: General information (production default)
- **warn**: Warning messages
- **error**: Error messages
- **fatal**: Fatal errors (exits)
- **panic**: Panic messages

### Structured Logging

```go
logger.Info().
    Str("user_id", userID).
    Str("email", email).
    Int("age", age).
    Msg("User created")

// Output (JSON):
// {"level":"info","user_id":"123","email":"user@example.com","age":25,"time":"2024-01-01T12:00:00Z","message":"User created"}
```

### Context-Enhanced Logging

```go
// Middleware enhances logger with request context
logger := middleware.GetLogger(c)

logger.Info().Msg("Processing request")
// Automatically includes: request_id, user_id, method, path, ip, trace_id, span_id
```

## New Relic Integration

### New Relic Setup

```go
func NewLoggerService(cfg *ObservabilityConfig) *LoggerService {
    app, err := newrelic.NewApplication(
        newrelic.ConfigAppName(cfg.ServiceName),
        newrelic.ConfigLicense(cfg.NewRelic.LicenseKey),
        newrelic.ConfigAppLogForwardingEnabled(cfg.NewRelic.AppLogForwardingEnabled),
        newrelic.ConfigDistributedTracerEnabled(cfg.NewRelic.DistributedTracingEnabled),
    )
    
    return &LoggerService{app: app}
}
```

### APM Features

**Automatic Tracking**:
- HTTP request/response times
- Database query performance
- External service calls
- Error rates
- Throughput

**Custom Attributes**:
```go
txn := newrelic.FromContext(ctx)
if txn != nil {
    txn.AddAttribute("user_id", userID)
    txn.AddAttribute("plan", "premium")
}
```

## Distributed Tracing

### Trace Context

```go
// Middleware adds trace context to logger
if txn != nil {
    metadata := txn.GetLinkingMetadata()
    logger = logger.With().
        Str("trace.id", metadata.TraceID).
        Str("span.id", metadata.SpanID).
        Logger()
}
```

### Benefits

- **Request correlation**: Track requests across services
- **Performance insights**: Identify bottlenecks
- **Error tracking**: See full error context
- **Dependency mapping**: Visualize service dependencies

## Metrics

### Database Metrics

```go
// Automatically tracked by New Relic:
// - Query execution time
// - Slow queries
// - Connection pool stats
```

### Custom Metrics

```go
// Record custom metrics
if txn != nil {
    txn.RecordCustomMetric("Custom/Users/Created", 1)
}
```

## Best Practices

### 1. Use Structured Logging

```go
// ✅ Good: Structured
logger.Info().
    Str("user_id", userID).
    Str("action", "login").
    Msg("User logged in")

// ❌ Bad: Unstructured
logger.Info().Msg(fmt.Sprintf("User %s logged in", userID))
```

### 2. Use Appropriate Log Levels

```go
// ✅ Good
logger.Debug().Msg("Detailed debug info")  // Development
logger.Info().Msg("User created")          // Production
logger.Error().Err(err).Msg("Failed")      // Errors

// ❌ Bad
logger.Info().Msg("Detailed debug info")   // Too verbose for production
```

### 3. Never Log Sensitive Data

```go
// ✅ Good
logger.Info().Str("email", user.Email).Msg("User created")

// ❌ Bad
logger.Info().Str("password", password).Msg("User created")  // Never!
```

### 4. Use Context-Enhanced Logger

```go
// ✅ Good
logger := middleware.GetLogger(c)
logger.Info().Msg("Processing")  // Includes request_id automatically

// ❌ Bad
s.server.Logger.Info().Msg("Processing")  // Missing context
```

## Summary

Observability provides:

✅ **Structured logging** - JSON logs for easy parsing
✅ **APM monitoring** - Performance insights
✅ **Distributed tracing** - Request correlation
✅ **Error tracking** - Full error context
✅ **Metrics** - Custom and automatic metrics

**Key Takeaways**:
1. Use structured logging
2. Appropriate log levels
3. Never log sensitive data
4. Use context-enhanced logger
5. Monitor with New Relic
