package job

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Sameer16536/go-boilerplate/internal/config"
	"github.com/Sameer16536/go-boilerplate/internal/lib/email"
	"github.com/hibiken/asynq"
	"github.com/rs/zerolog"
)

func (j *JobService) InitHandlers(config *config.Config, logger *zerolog.Logger) {
	j.emailClient = email.NewClient(config, logger)
}

func (j *JobService) handleWelcomeEmailTask(ctx context.Context, t *asynq.Task) error {
	if j.emailClient == nil {
		return fmt.Errorf("email client not initialized: %w", asynq.SkipRetry)
	}
	var p WelcomeEmailPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		return fmt.Errorf("failed to unmarshal welcome email payload: %w: %w", err, asynq.SkipRetry)
	}

	taskID, _ := asynq.GetTaskID(ctx)
	j.logger.Info().
		Str("task_id", taskID).
		Str("type", "welcome").
		Msg("Processing welcome email task")

	err := j.emailClient.SendWelcomeEmail(
		p.To,
		p.FirstName,
	)
	if err != nil {
		j.logger.Error().
			Str("task_id", taskID).
			Str("type", "welcome").
			Err(err).
			Msg("Failed to send welcome email")
		return err
	}

	j.logger.Info().
		Str("task_id", taskID).
		Str("type", "welcome").
		Msg("Successfully sent welcome email")
	return nil
}
