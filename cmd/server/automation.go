package main

import (
	"context"
	"strings"
	"time"

	"github.com/akane-bot/akane/internal/application/automation"
)

// automationCommands adapts the automation service to the command capability.
// It parses "[when, text...]" and enforces chat-scoped scheduling: a job always
// sends back to the chat it was created in.
type automationCommands struct {
	svc *automation.Service
	now func() time.Time
}

func (a automationCommands) Schedule(ctx context.Context, sessionID, chat, sender string, args []string) (string, error) {
	if len(args) < 2 {
		return "", errScheduleUsage
	}
	runAt, err := automation.ParseWhen(args[0], a.now())
	if err != nil {
		return "", err
	}
	text := strings.Join(args[1:], " ")
	return a.svc.Schedule(ctx, automation.ScheduleInput{
		SessionID: sessionID, Chat: chat, Text: text, RunAt: runAt,
		IdempotencyKey: "", MaxAttempts: 3,
	})
}

func (a automationCommands) CancelJob(ctx context.Context, id string) (bool, error) {
	return a.svc.Cancel(ctx, id)
}

func (a automationCommands) JobStatus(ctx context.Context, id string) (string, error) {
	return a.svc.Status(ctx, id)
}

type scheduleUsageError struct{}

func (scheduleUsageError) Error() string { return "usage: <RFC3339|+duration> <text>" }

var errScheduleUsage = scheduleUsageError{}
