# Go Boilerplate - Complete Documentation Index

This directory contains comprehensive documentation for the Go Boilerplate project. Each document provides in-depth explanations of different aspects of the codebase, written from the perspective of a senior backend engineer with 10+ years of Go experience.

## 📚 Documentation Structure

### Core Architecture
- **[01-architecture-overview.md](./01-architecture-overview.md)** - High-level architecture, design patterns, and architectural decisions
- **[02-folder-structure.md](./02-folder-structure.md)** - Complete folder structure with explanations

### Configuration & Setup
- **[03-configuration-system.md](./03-configuration-system.md)** - Environment variables, config management, and observability setup

### Application Layers
- **[04-server-initialization.md](./04-server-initialization.md)** - Server lifecycle, startup sequence, and graceful shutdown
- **[05-middleware-layer.md](./05-middleware-layer.md)** - All middleware implementations and their purposes
- **[06-routing-handlers.md](./06-routing-handlers.md)** - Router setup, handler patterns, and request flow
- **[07-service-layer.md](./07-service-layer.md)** - Business logic layer and service patterns
- **[08-repository-layer.md](./08-repository-layer.md)** - Data access patterns and database interactions

### Infrastructure
- **[09-database-layer.md](./09-database-layer.md)** - PostgreSQL setup, connection pooling, migrations, and tracing
- **[10-error-handling.md](./10-error-handling.md)** - Error types, HTTP errors, and error handling patterns
- **[11-observability-logging.md](./11-observability-logging.md)** - Logging, tracing, and New Relic integration

### Libraries & Utilities
- **[12-job-processing.md](./12-job-processing.md)** - Background job system with Asynq and Redis
- **[13-email-system.md](./13-email-system.md)** - Email service with Resend and template management
- **[14-authentication.md](./14-authentication.md)** - Clerk integration and auth middleware

### Testing & Best Practices
- **[15-testing-infrastructure.md](./15-testing-infrastructure.md)** - Test patterns, Testcontainers, and testing utilities
- **[16-best-practices.md](./16-best-practices.md)** - Go best practices, tips, and common patterns
- **[17-module-reference.md](./17-module-reference.md)** - Complete module and package reference

## 🎯 Quick Navigation

### For New Developers
Start here to understand the project:
1. [Architecture Overview](./01-architecture-overview.md)
2. [Folder Structure](./02-folder-structure.md)
3. [Server Initialization](./04-server-initialization.md)

### For Backend Engineers
Deep dive into implementation:
1. [Middleware Layer](./05-middleware-layer.md)
2. [Service Layer](./07-service-layer.md)
3. [Database Layer](./09-database-layer.md)
4. [Error Handling](./10-error-handling.md)

### For DevOps/SRE
Production and observability:
1. [Configuration System](./03-configuration-system.md)
2. [Observability & Logging](./11-observability-logging.md)
3. [Best Practices](./16-best-practices.md)

## 📖 How to Use This Documentation

Each document follows a consistent structure:
- **Overview**: What this module/layer does
- **Key Concepts**: Important patterns and principles
- **Implementation Details**: How it's implemented
- **Code Examples**: Real examples from the codebase
- **Why It's Written This Way**: Architectural decisions and rationale
- **Best Practices**: Tips and recommendations

## 🔍 Key Technologies

- **Framework**: Echo v4 (High-performance HTTP framework)
- **Database**: PostgreSQL with pgx/v5 driver
- **Authentication**: Clerk SDK
- **Background Jobs**: Asynq (Redis-based)
- **Email**: Resend
- **Observability**: New Relic APM + Zerolog
- **Testing**: Testcontainers
- **Configuration**: Koanf
- **Validation**: go-playground/validator

## 💡 Design Philosophy

This boilerplate follows these core principles:

1. **Clean Architecture**: Clear separation of concerns across layers
2. **Dependency Injection**: Explicit dependencies for testability
3. **Production-Ready**: Built-in observability, error handling, and graceful shutdown
4. **Type Safety**: Leveraging Go's type system for reliability
5. **Testability**: Comprehensive testing infrastructure
6. **Scalability**: Connection pooling, background jobs, and efficient resource management

## 🚀 Getting Started

If you're new to this codebase:

1. Read the [Architecture Overview](./01-architecture-overview.md) to understand the big picture
2. Review the [Folder Structure](./02-folder-structure.md) to know where things are
3. Study the [Server Initialization](./04-server-initialization.md) to understand the startup flow
4. Explore specific layers based on your needs

## 📝 Contributing to Documentation

When adding new features:
- Update the relevant documentation file
- Add code examples where helpful
- Explain the "why" behind design decisions
- Keep documentation in sync with code changes

---

**Last Updated**: January 2026
**Go Version**: 1.25.5
**Maintained By**: Sameer Marathe
