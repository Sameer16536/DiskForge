# Configuration System

## Table of Contents
- [Overview](#overview)
- [Configuration Structure](#configuration-structure)
- [Environment Variables](#environment-variables)
- [Configuration Loading](#configuration-loading)
- [Observability Configuration](#observability-configuration)
- [Best Practices](#best-practices)

## Overview

The configuration system uses **Koanf** for loading environment variables and **go-playground/validator** for validation. All configuration is loaded at startup and validated before the application starts.

### Key Features

- ✅ **Type-safe configuration** - Strongly typed structs
- ✅ **Environment-based** - Different configs per environment
- ✅ **Validation** - Fails fast on invalid config
- ✅ **Prefix-based** - All vars prefixed with `BOILERPLATE_`
- ✅ **Nested structures** - Organized by domain

## Configuration Structure

### Main Config Struct

```go
// internal/config/config.go
type Config struct {
    Primary       Primary              `koanf:"primary" validate:"required"`
    Server        ServerConfig         `koanf:"server" validate:"required"`
    Database      DatabaseConfig       `koanf:"database" validate:"required"`
    Auth          AuthConfig           `koanf:"auth" validate:"required"`
    Redis         RedisConfig          `koanf:"redis" validate:"required"`
    Integration   IntegrationConfig    `koanf:"integration" validate:"required"`
    Observability *ObservabilityConfig `koanf:"observability"`
}
```

### Configuration Sections

#### 1. Primary Configuration

```go
type Primary struct {
    Env string `koanf:"env" validate:"required"`
}
```

**Purpose**: Core application settings

**Environment Variables**:
- `BOILERPLATE_PRIMARY_ENV` - Environment name (local, dev, staging, production)

**Why separate?**
- Used for environment-specific behavior
- Controls migration execution
- Affects logging verbosity

---

#### 2. Server Configuration

```go
type ServerConfig struct {
    Port               string   `koanf:"port" validate:"required"`
    ReadTimeout        int      `koanf:"read_timeout" validate:"required"`
    WriteTimeout       int      `koanf:"write_timeout" validate:"required"`
    IdleTimeout        int      `koanf:"idle_timeout" validate:"required"`
    CORSAllowedOrigins []string `koanf:"cors_allowed_origins" validate:"required"`
}
```

**Purpose**: HTTP server settings

**Environment Variables**:
- `BOILERPLATE_SERVER_PORT` - Server port (default: 8080)
- `BOILERPLATE_SERVER_READ_TIMEOUT` - Read timeout in seconds
- `BOILERPLATE_SERVER_WRITE_TIMEOUT` - Write timeout in seconds
- `BOILERPLATE_SERVER_IDLE_TIMEOUT` - Idle timeout in seconds
- `BOILERPLATE_SERVER_CORS_ALLOWED_ORIGINS` - Comma-separated allowed origins

**Why these timeouts?**
- **ReadTimeout**: Prevents slow clients from holding connections
- **WriteTimeout**: Prevents slow responses from blocking
- **IdleTimeout**: Cleans up idle keep-alive connections

**Example**:
```bash
BOILERPLATE_SERVER_PORT=8080
BOILERPLATE_SERVER_READ_TIMEOUT=10
BOILERPLATE_SERVER_WRITE_TIMEOUT=10
BOILERPLATE_SERVER_IDLE_TIMEOUT=120
BOILERPLATE_SERVER_CORS_ALLOWED_ORIGINS=http://localhost:3000,https://app.example.com
```

---

#### 3. Database Configuration

```go
type DatabaseConfig struct {
    Host            string `koanf:"host" validate:"required"`
    Port            int    `koanf:"port" validate:"required"`
    User            string `koanf:"user" validate:"required"`
    Password        string `koanf:"password"`
    Name            string `koanf:"name" validate:"required"`
    SSLMode         string `koanf:"ssl_mode" validate:"required"`
    MaxOpenConns    int    `koanf:"max_open_conns" validate:"required"`
    MaxIdleConns    int    `koanf:"max_idle_conns" validate:"required"`
    ConnMaxLifetime int    `koanf:"conn_max_lifetime" validate:"required"`
    ConnMaxIdleTime int    `koanf:"conn_max_idle_time" validate:"required"`
}
```

**Purpose**: PostgreSQL connection settings

**Environment Variables**:
- `BOILERPLATE_DATABASE_HOST` - Database host
- `BOILERPLATE_DATABASE_PORT` - Database port (default: 5432)
- `BOILERPLATE_DATABASE_USER` - Database user
- `BOILERPLATE_DATABASE_PASSWORD` - Database password
- `BOILERPLATE_DATABASE_NAME` - Database name
- `BOILERPLATE_DATABASE_SSL_MODE` - SSL mode (disable, require, verify-ca, verify-full)
- `BOILERPLATE_DATABASE_MAX_OPEN_CONNS` - Max open connections
- `BOILERPLATE_DATABASE_MAX_IDLE_CONNS` - Max idle connections
- `BOILERPLATE_DATABASE_CONN_MAX_LIFETIME` - Connection max lifetime (seconds)
- `BOILERPLATE_DATABASE_CONN_MAX_IDLE_TIME` - Connection max idle time (seconds)

**Connection Pool Settings**:

```bash
# Recommended production settings
BOILERPLATE_DATABASE_MAX_OPEN_CONNS=25
BOILERPLATE_DATABASE_MAX_IDLE_CONNS=5
BOILERPLATE_DATABASE_CONN_MAX_LIFETIME=300  # 5 minutes
BOILERPLATE_DATABASE_CONN_MAX_IDLE_TIME=60  # 1 minute
```

**Why these settings?**
- **MaxOpenConns**: Prevents overwhelming the database
- **MaxIdleConns**: Keeps connections ready for reuse
- **ConnMaxLifetime**: Prevents stale connections
- **ConnMaxIdleTime**: Cleans up unused connections

---

#### 4. Redis Configuration

```go
type RedisConfig struct {
    Address string `koanf:"address" validate:"required"`
}
```

**Purpose**: Redis connection settings

**Environment Variables**:
- `BOILERPLATE_REDIS_ADDRESS` - Redis address (host:port)

**Example**:
```bash
BOILERPLATE_REDIS_ADDRESS=localhost:6379
```

**Why Redis?**
- Background job queue (Asynq)
- Caching (future use)
- Session storage (future use)

---

#### 5. Integration Configuration

```go
type IntegrationConfig struct {
    ResendAPIKey string `koanf:"resend_api_key" validate:"required"`
}
```

**Purpose**: Third-party service credentials

**Environment Variables**:
- `BOILERPLATE_INTEGRATION_RESEND_API_KEY` - Resend API key for emails

**Why separate integrations?**
- Easy to add new integrations
- Clear separation of credentials
- Easy to audit external dependencies

---

#### 6. Auth Configuration

```go
type AuthConfig struct {
    SecretKey string `koanf:"secret_key" validate:"required"`
}
```

**Purpose**: Authentication settings

**Environment Variables**:
- `BOILERPLATE_AUTH_SECRET_KEY` - Clerk secret key

**Security Note**: Never commit this to version control!

---

## Observability Configuration

### Structure

```go
// internal/config/observability.go
type ObservabilityConfig struct {
    ServiceName  string              `koanf:"service_name" validate:"required"`
    Environment  string              `koanf:"environment" validate:"required"`
    Logging      LoggingConfig       `koanf:"logging" validate:"required"`
    NewRelic     NewRelicConfig      `koanf:"new_relic"`
    HealthChecks HealthChecksConfig  `koanf:"health_checks"`
}

type LoggingConfig struct {
    Level              string        `koanf:"level" validate:"required,oneof=trace debug info warn error fatal panic"`
    Format             string        `koanf:"format" validate:"required,oneof=json console"`
    SlowQueryThreshold time.Duration `koanf:"slow_query_threshold"`
}

type NewRelicConfig struct {
    LicenseKey                string `koanf:"license_key"`
    AppLogForwardingEnabled   bool   `koanf:"app_log_forwarding_enabled"`
    DistributedTracingEnabled bool   `koanf:"distributed_tracing_enabled"`
    DebugLogging              bool   `koanf:"debug_logging"`
}

type HealthChecksConfig struct {
    Enabled bool `koanf:"enabled"`
}
```

### Environment Variables

```bash
# Logging
BOILERPLATE_OBSERVABILITY_LOGGING_LEVEL=info
BOILERPLATE_OBSERVABILITY_LOGGING_FORMAT=json
BOILERPLATE_OBSERVABILITY_LOGGING_SLOW_QUERY_THRESHOLD=100ms

# New Relic
BOILERPLATE_OBSERVABILITY_NEW_RELIC_LICENSE_KEY=your-license-key
BOILERPLATE_OBSERVABILITY_NEW_RELIC_APP_LOG_FORWARDING_ENABLED=true
BOILERPLATE_OBSERVABILITY_NEW_RELIC_DISTRIBUTED_TRACING_ENABLED=true
BOILERPLATE_OBSERVABILITY_NEW_RELIC_DEBUG_LOGGING=false

# Health Checks
BOILERPLATE_OBSERVABILITY_HEALTH_CHECKS_ENABLED=true
```

### Log Levels

- **trace**: Most verbose, includes all details
- **debug**: Development debugging
- **info**: General information (production default)
- **warn**: Warning messages
- **error**: Error messages
- **fatal**: Fatal errors (exits application)
- **panic**: Panic messages (exits with stack trace)

### Log Formats

- **json**: Structured JSON logs (production)
- **console**: Human-readable console logs (development)

**Why JSON in production?**
- Easy to parse by log aggregators
- Structured data for querying
- Better for New Relic log forwarding

## Configuration Loading

### Loading Process

```go
// internal/config/config.go
func LoadConfig() (*Config, error) {
    // 1. Create logger for config loading
    logger := zerolog.New(zerolog.ConsoleWriter{Out: os.Stderr}).
        With().Timestamp().Logger()
    
    // 2. Initialize Koanf
    k := koanf.New(".")
    
    // 3. Load environment variables with prefix
    err := k.Load(env.Provider("BOILERPLATE_", ".", func(s string) string {
        return strings.ToLower(strings.TrimPrefix(s, "BOILERPLATE_"))
    }), nil)
    
    // 4. Unmarshal into Config struct
    mainConfig := &Config{}
    err = k.Unmarshal("", mainConfig)
    
    // 5. Validate configuration
    validate := validator.New()
    err = validate.Struct(mainConfig)
    
    // 6. Set default observability config if not provided
    if mainConfig.Observability == nil {
        mainConfig.Observability = DefaultObservabilityConfig()
    }
    
    // 7. Override service name and environment
    mainConfig.Observability.ServiceName = "boilerplate"
    mainConfig.Observability.Environment = mainConfig.Primary.Env
    
    return mainConfig, nil
}
```

### Why This Process?

1. **Prefix-based loading**: Prevents conflicts with other env vars
2. **Automatic transformation**: `BOILERPLATE_DATABASE_HOST` → `database.host`
3. **Validation**: Fails fast on missing/invalid config
4. **Defaults**: Sensible defaults for optional config
5. **Type safety**: Compile-time checking of config usage

### Environment Variable Transformation

```
BOILERPLATE_DATABASE_HOST=localhost
         ↓
database.host = "localhost"
         ↓
Config.Database.Host = "localhost"
```

The transformation:
1. Removes `BOILERPLATE_` prefix
2. Converts to lowercase
3. Replaces `_` with `.` for nesting
4. Maps to struct fields using `koanf` tags

## Environment Variables

### Complete List

```bash
# Primary
BOILERPLATE_PRIMARY_ENV=local

# Server
BOILERPLATE_SERVER_PORT=8080
BOILERPLATE_SERVER_READ_TIMEOUT=10
BOILERPLATE_SERVER_WRITE_TIMEOUT=10
BOILERPLATE_SERVER_IDLE_TIMEOUT=120
BOILERPLATE_SERVER_CORS_ALLOWED_ORIGINS=http://localhost:3000

# Database
BOILERPLATE_DATABASE_HOST=localhost
BOILERPLATE_DATABASE_PORT=5432
BOILERPLATE_DATABASE_USER=postgres
BOILERPLATE_DATABASE_PASSWORD=postgres
BOILERPLATE_DATABASE_NAME=boilerplate
BOILERPLATE_DATABASE_SSL_MODE=disable
BOILERPLATE_DATABASE_MAX_OPEN_CONNS=25
BOILERPLATE_DATABASE_MAX_IDLE_CONNS=5
BOILERPLATE_DATABASE_CONN_MAX_LIFETIME=300
BOILERPLATE_DATABASE_CONN_MAX_IDLE_TIME=60

# Redis
BOILERPLATE_REDIS_ADDRESS=localhost:6379

# Auth
BOILERPLATE_AUTH_SECRET_KEY=your-clerk-secret-key

# Integration
BOILERPLATE_INTEGRATION_RESEND_API_KEY=your-resend-api-key

# Observability - Logging
BOILERPLATE_OBSERVABILITY_LOGGING_LEVEL=info
BOILERPLATE_OBSERVABILITY_LOGGING_FORMAT=json
BOILERPLATE_OBSERVABILITY_LOGGING_SLOW_QUERY_THRESHOLD=100ms

# Observability - New Relic
BOILERPLATE_OBSERVABILITY_NEW_RELIC_LICENSE_KEY=your-license-key
BOILERPLATE_OBSERVABILITY_NEW_RELIC_APP_LOG_FORWARDING_ENABLED=true
BOILERPLATE_OBSERVABILITY_NEW_RELIC_DISTRIBUTED_TRACING_ENABLED=true
BOILERPLATE_OBSERVABILITY_NEW_RELIC_DEBUG_LOGGING=false

# Observability - Health Checks
BOILERPLATE_OBSERVABILITY_HEALTH_CHECKS_ENABLED=true
```

### Environment-Specific Configs

#### Local Development

```bash
BOILERPLATE_PRIMARY_ENV=local
BOILERPLATE_OBSERVABILITY_LOGGING_LEVEL=debug
BOILERPLATE_OBSERVABILITY_LOGGING_FORMAT=console
BOILERPLATE_DATABASE_SSL_MODE=disable
```

#### Production

```bash
BOILERPLATE_PRIMARY_ENV=production
BOILERPLATE_OBSERVABILITY_LOGGING_LEVEL=info
BOILERPLATE_OBSERVABILITY_LOGGING_FORMAT=json
BOILERPLATE_DATABASE_SSL_MODE=require
BOILERPLATE_OBSERVABILITY_NEW_RELIC_APP_LOG_FORWARDING_ENABLED=true
```

## Best Practices

### 1. Never Hardcode Secrets

❌ **Bad**:
```go
apiKey := "sk_live_1234567890"
```

✅ **Good**:
```go
apiKey := cfg.Integration.ResendAPIKey
```

### 2. Use Validation Tags

```go
type ServerConfig struct {
    Port string `koanf:"port" validate:"required"`
    //                         ↑ Validation tag
}
```

**Available validators**:
- `required`: Field must be present
- `oneof=a b c`: Must be one of specified values
- `min=1`: Minimum value
- `max=100`: Maximum value

### 3. Provide Defaults for Optional Config

```go
if mainConfig.Observability == nil {
    mainConfig.Observability = DefaultObservabilityConfig()
}
```

### 4. Use .env.sample

Provide a `.env.sample` file with all required variables:

```bash
# Copy this file to .env and fill in your values
BOILERPLATE_PRIMARY_ENV=local
BOILERPLATE_SERVER_PORT=8080
# ... etc
```

### 5. Document Environment Variables

Always document what each variable does and its valid values.

### 6. Fail Fast on Invalid Config

```go
if err := validate.Struct(mainConfig); err != nil {
    logger.Fatal().Err(err).Msg("config validation failed")
}
```

**Why?**
- Catches configuration errors at startup
- Prevents runtime failures
- Clear error messages

### 7. Use Prefixes to Avoid Conflicts

All variables prefixed with `BOILERPLATE_` prevents conflicts with:
- System environment variables
- Other applications
- CI/CD variables

### 8. Type-Safe Configuration

```go
// ✅ Type-safe
timeout := time.Duration(cfg.Server.ReadTimeout) * time.Second

// ❌ Not type-safe
timeout := os.Getenv("TIMEOUT") // string, need to parse
```

## Configuration in Different Layers

### In Handlers

```go
type HealthHandler struct {
    server *server.Server
}

func (h *HealthHandler) Check(c echo.Context) error {
    // Access config through server
    env := h.server.Config.Primary.Env
    // ...
}
```

### In Services

```go
type EmailService struct {
    server *server.Server
}

func (s *EmailService) Send() error {
    // Access config through server
    apiKey := s.server.Config.Integration.ResendAPIKey
    // ...
}
```

### In Middleware

```go
func (m *GlobalMiddlewares) CORS() echo.MiddlewareFunc {
    return middleware.CORSWithConfig(middleware.CORSConfig{
        AllowOrigins: m.server.Config.Server.CORSAllowedOrigins,
    })
}
```

## Summary

The configuration system provides:

✅ **Type safety** - Compile-time checking
✅ **Validation** - Fails fast on invalid config
✅ **Environment-based** - Different configs per environment
✅ **Centralized** - Single source of truth
✅ **Documented** - Clear structure and documentation
✅ **Secure** - No hardcoded secrets
✅ **Flexible** - Easy to add new configuration

**Key Takeaways**:
1. All config loaded at startup
2. Validated before application starts
3. Accessed through `server.Config`
4. Environment variables prefixed with `BOILERPLATE_`
5. Type-safe and well-structured
