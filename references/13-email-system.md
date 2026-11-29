# Email System

## Table of Contents
- [Overview](#overview)
- [Email Client](#email-client)
- [Templates](#templates)
- [Sending Emails](#sending-emails)
- [Background Jobs](#background-jobs)
- [Best Practices](#best-practices)

## Overview

The email system uses **Resend** for transactional emails with HTML templates. Emails are sent asynchronously via background jobs for better performance.

## Email Client

### Client Structure

```go
// internal/lib/email/client.go
type Client struct {
    client *resend.Client
    logger *zerolog.Logger
}

func NewClient(cfg *config.Config, logger *zerolog.Logger) *Client {
    return &Client{
        client: resend.NewClient(cfg.Integration.ResendAPIKey),
        logger: logger,
    }
}
```

### Send Email Method

```go
func (c *Client) SendEmail(to, subject string, templateName Template, data map[string]string) error {
    // 1. Load template
    tmplPath := fmt.Sprintf("%s/%s.html", "templates/emails", templateName)
    tmpl, err := template.ParseFiles(tmplPath)
    if err != nil {
        return errors.Wrapf(err, "failed to parse email template %s", templateName)
    }
    
    // 2. Execute template
    var body bytes.Buffer
    if err := tmpl.Execute(&body, data); err != nil {
        return errors.Wrapf(err, "failed to execute email template %s", templateName)
    }
    
    // 3. Send email
    params := &resend.SendEmailRequest{
        From:    "Boilerplate <onboarding@resend.dev>",
        To:      []string{to},
        Subject: subject,
        Html:    body.String(),
    }
    
    _, err = c.client.Emails.Send(params)
    if err != nil {
        return fmt.Errorf("failed to send email: %w", err)
    }
    
    return nil
}
```

## Templates

### Template Definition

```go
// internal/lib/email/templates.go
type Template string

const (
    TemplateWelcome       Template = "welcome"
    TemplatePasswordReset Template = "password_reset"
    // Add more templates...
)
```

### HTML Template

```html
<!-- templates/emails/welcome.html -->
<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <title>Welcome!</title>
</head>
<body>
    <h1>Welcome, {{.first_name}}!</h1>
    <p>Thanks for signing up.</p>
</body>
</html>
```

## Sending Emails

### Synchronous (Not Recommended)

```go
err := emailClient.SendEmail(
    user.Email,
    "Welcome!",
    email.TemplateWelcome,
    map[string]string{
        "first_name": user.FirstName,
    },
)
```

**Why not recommended?**
- Blocks request
- Slow response time
- Poor user experience

### Asynchronous (Recommended)

```go
// Enqueue background job
payload := job.WelcomeEmailPayload{
    UserID:    user.ID,
    Email:     user.Email,
    FirstName: user.FirstName,
}

payloadBytes, _ := json.Marshal(payload)
task := asynq.NewTask(job.TaskWelcome, payloadBytes)

jobService.Client.Enqueue(task)
```

**Benefits**:
- Fast response
- Automatic retries
- Better error handling
- Scalable

## Background Jobs

### Email Task Handler

```go
// internal/lib/job/email_tasks.go
func (j *JobService) handleWelcomeEmailTask(ctx context.Context, t *asynq.Task) error {
    // 1. Parse payload
    var payload WelcomeEmailPayload
    if err := json.Unmarshal(t.Payload(), &payload); err != nil {
        return fmt.Errorf("unmarshal failed: %w", err)
    }
    
    // 2. Send email
    err := j.emailClient.SendEmail(
        payload.Email,
        "Welcome to Boilerplate!",
        email.TemplateWelcome,
        map[string]string{
            "first_name": payload.FirstName,
        },
    )
    
    if err != nil {
        j.logger.Error().
            Err(err).
            Str("user_id", payload.UserID).
            Msg("Failed to send welcome email")
        return err
    }
    
    j.logger.Info().
        Str("user_id", payload.UserID).
        Msg("Welcome email sent successfully")
    
    return nil
}
```

## Best Practices

### 1. Use Templates

```go
// ✅ Good: Reusable template
emailClient.SendEmail(to, subject, email.TemplateWelcome, data)

// ❌ Bad: Hardcoded HTML
emailClient.SendEmail(to, subject, "<h1>Welcome</h1>", nil)
```

### 2. Send Asynchronously

```go
// ✅ Good: Background job
jobService.Client.Enqueue(task)

// ❌ Bad: Synchronous
emailClient.SendEmail(...)  // Blocks request
```

### 3. Handle Errors Gracefully

```go
// ✅ Good: Log and continue
if err := jobService.Client.Enqueue(task); err != nil {
    logger.Error().Err(err).Msg("Failed to enqueue email")
    // Don't fail user registration
}

// ❌ Bad: Fail entire operation
if err := emailClient.SendEmail(...); err != nil {
    return err  // User registration fails!
}
```

### 4. Use Proper From Address

```go
// ✅ Good: Branded sender
From: "Boilerplate <noreply@yourdomain.com>"

// ❌ Bad: Generic sender
From: "noreply@resend.dev"
```

## Summary

The email system provides:

✅ **Transactional emails** - Resend integration
✅ **HTML templates** - Reusable email designs
✅ **Async sending** - Background jobs
✅ **Error handling** - Automatic retries
✅ **Logging** - Email tracking

**Key Takeaways**:
1. Use HTML templates
2. Send emails asynchronously
3. Handle errors gracefully
4. Log email events
5. Use branded sender address
