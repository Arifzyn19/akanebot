package commands

import (
	"fmt"
	"strings"
	"time"

	"github.com/akane-bot/akane/internal/domain/command"
)

// RegisterAutomation registers owner-only job commands. They are thin: the
// AutomationService validates payloads, enforces limits and talks to the
// durable store.
func RegisterAutomation(reg *Registry) error {
	cmds := []struct {
		meta command.Metadata
		fn   Handler
	}{
		{
			meta: command.Metadata{
				Name: "schedule", Aliases: []string{"at"}, Category: command.CategoryAdmin,
				Description: "owner-only: send a message later", Usage: "schedule <RFC3339|+duration> <text>",
				OwnerOnly: true, Cooldown: 5 * time.Second,
			},
			fn: scheduleHandler,
		},
		{
			meta: command.Metadata{
				Name: "jobs", Category: command.CategoryAdmin,
				Description: "owner-only: show or cancel a job", Usage: "jobs [<job id>|cancel <job id>]",
				OwnerOnly: true, Cooldown: 3 * time.Second,
			},
			fn: jobsHandler,
		},
	}
	for _, m := range cmds {
		if err := reg.Register(m.meta, m.fn); err != nil {
			return fmt.Errorf("register automation %q: %w", m.meta.Name, err)
		}
	}
	return nil
}

func scheduleHandler(c *Context) (string, error) {
	if c.Automation == nil {
		return "automation is not configured.", nil
	}
	if len(c.Inv.Args) < 2 {
		return "", Usage(c.Inv.Usage)
	}
	// Re-join: the message text after the time argument is free-form.
	text := strings.Join(c.Inv.Args[1:], " ")
	id, err := c.Automation.Schedule(c, c.SessionID, c.Inv.Chat, c.Inv.Sender, []string{c.Inv.Args[0], text})
	if err != nil {
		return "could not schedule: " + err.Error(), nil
	}
	return "scheduled job " + id, nil
}

func jobsHandler(c *Context) (string, error) {
	if c.Automation == nil {
		return "automation is not configured.", nil
	}
	if len(c.Inv.Args) == 0 {
		return "usage: " + c.Inv.Usage + "\nexample: jobs cancel 3f2a", nil
	}
	if c.Inv.Args[0] == "cancel" {
		if len(c.Inv.Args) != 2 {
			return "", Usage(c.Inv.Usage)
		}
		ok, err := c.Automation.CancelJob(c, c.Inv.Args[1])
		if err != nil {
			return "cancel failed: " + err.Error(), nil
		}
		if !ok {
			return "job is already finished or does not exist.", nil
		}
		return "job " + c.Inv.Args[1] + " canceled.", nil
	}
	if len(c.Inv.Args) != 1 {
		return "", Usage(c.Inv.Usage)
	}
	status, err := c.Automation.JobStatus(c, c.Inv.Args[0])
	if err != nil {
		return "lookup failed: " + err.Error(), nil
	}
	return status, nil
}
