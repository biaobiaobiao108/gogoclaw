package tools

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
	"github.com/biaobiaobiao108/gogoclaw/pkg/cron"
)

func (t *CronTool) enableJob(ctx context.Context, args map[string]any, enable bool) *ToolResult {
	jobID, ok := args["job_id"].(string)
	if !ok || jobID == "" {
		return ErrorResult("job_id is required for enable/disable")
	}

	job, ok := t.cronService.GetJob(jobID)
	if !ok {
		return ErrorResult(fmt.Sprintf("Job %s not found", jobID))
	}
	if !t.canAccessJob(ctx, job) {
		return ErrorResult(fmt.Sprintf("Job %s is not accessible from this channel", jobID))
	}

	updatedJob, err := t.cronService.EnableJob(jobID, enable)
	if err != nil {
		return ErrorResult(fmt.Sprintf("Error changing job: %v", err))
	}
	if updatedJob == nil {
		return ErrorResult(fmt.Sprintf("Job %s not found", jobID))
	}

	status := "enabled"
	if !enable {
		status = "disabled"
	}
	return SilentResult(fmt.Sprintf("Cron job '%s' %s", updatedJob.Name, status))
}

// ExecuteJob executes a cron job through the agent
func (t *CronTool) ExecuteJob(ctx context.Context, job *cron.CronJob) (string, error) {
	// Get channel/chatID from job payload
	channel := job.Payload.Channel
	chatID := job.Payload.To

	// Default values if not set
	if channel == "" {
		channel = "cli"
	}
	if chatID == "" {
		chatID = "direct"
	}

	sessionKey := fmt.Sprintf("agent:cron-%s-%s", job.ID, uuid.New().String())
	// Execute command if present
	if job.Payload.Command != "" {
		if !t.execEnabled || t.execTool == nil {
			output := "Error executing scheduled command: command execution is disabled"
			pubErr := t.publishCommandResult(channel, chatID, sessionKey, output)
			if pubErr != nil {
				return "", fmt.Errorf("%s; publish result: %w", output, pubErr)
			}
			return "", fmt.Errorf("%s", output)
		}

		args := map[string]any{
			"action":    "run",
			"command":   job.Payload.Command,
			"__channel": channel,
			"__chat_id": chatID,
		}

		result := t.execTool.Execute(WithToolContext(ctx, channel, chatID), args)
		var output string
		if result.IsError {
			output = fmt.Sprintf("Error executing scheduled command: %s", result.ForLLM)
		} else {
			output = fmt.Sprintf("Scheduled command '%s' executed:\n%s", job.Payload.Command, result.ForLLM)
		}

		pubErr := t.publishCommandResult(channel, chatID, sessionKey, output)
		if pubErr != nil {
			return "", fmt.Errorf("publish scheduled command result: %w", pubErr)
		}
		if result.IsError {
			return "", fmt.Errorf("%s", output)
		}
		return "ok", nil
	}

	// Call agent with the job message
	response, err := t.executor.ProcessDirectWithChannel(
		ctx,
		job.Payload.Message,
		sessionKey,
		channel,
		chatID,
	)
	if err != nil {
		return "", fmt.Errorf("execute scheduled agent task: %w", err)
	}

	if response != "" {
		if err := t.executor.PublishResponseIfNeededChecked(ctx, channel, chatID, sessionKey, response); err != nil {
			return "", fmt.Errorf("publish scheduled agent response: %w", err)
		}
	}
	return "ok", nil
}

func (t *CronTool) publishCommandResult(channel, chatID, sessionKey, output string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if t.channels.TracksPlatformTextDelivery(channel) {
		return t.executor.PublishResponseIfNeededChecked(ctx, channel, chatID, sessionKey, output)
	}
	return t.msgBus.PublishOutbound(ctx, bus.OutboundMessage{
		Context: bus.NewOutboundContext(channel, chatID, ""),
		Content: output,
	})
}
