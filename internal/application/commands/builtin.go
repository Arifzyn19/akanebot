package commands

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/akane-bot/akane/internal/domain/command"
)

// RegisterBuiltins registers the sample command set. Diagnostics may be nil;
// !status and !diag then report that status is unavailable.
func RegisterBuiltins(reg *Registry, diag Diagnostics) error {
	builtins := []struct {
		meta command.Metadata
		fn   Handler
	}{
		{
			meta: command.Metadata{
				Name:        "help",
				Aliases:     []string{"h", "commands"},
				Category:    command.CategoryGeneral,
				Description: "list commands or show help for one command",
				Usage:       "help [command]",
			},
			fn: helpHandler,
		},
		{
			meta: command.Metadata{
				Name:        "ping",
				Category:    command.CategoryGeneral,
				Description: "check that the bot is alive",
				Usage:       "ping",
				Cooldown:    2 * time.Second,
			},
			fn: pingHandler,
		},
		{
			meta: command.Metadata{
				Name:        "status",
				Category:    command.CategoryGeneral,
				Description: "show connection and runtime status",
				Usage:       "status",
				Cooldown:    5 * time.Second,
			},
			fn: statusHandler,
		},
		{
			meta: command.Metadata{
				Name:        "diag",
				Aliases:     []string{"diagnostics"},
				Category:    command.CategoryAdmin,
				Description: "owner-only diagnostics: build, memory and event counters",
				Usage:       "diag",
				OwnerOnly:   true,
				Cooldown:    5 * time.Second,
			},
			fn: diagHandler,
		},
	}
	for _, b := range builtins {
		if err := reg.Register(b.meta, b.fn); err != nil {
			return fmt.Errorf("register builtin %q: %w", b.meta.Name, err)
		}
	}
	return nil
}

func helpHandler(c *Context) (string, error) {
	prefix := c.Prefix
	if len(c.Inv.Args) > 0 {
		want := strings.ToLower(c.Inv.Args[0])
		for _, m := range c.Commands {
			if m.Name == want {
				return renderCommand(prefix, m), nil
			}
			for _, a := range m.Aliases {
				if a == want {
					return renderCommand(prefix, m), nil
				}
			}
		}
		return "", command.ErrUnknownCommand
	}

	if len(c.Commands) == 0 {
		return "no commands available.", nil
	}

	byCategory := map[command.Category][]command.Metadata{}
	for _, m := range c.Commands {
		byCategory[m.Category] = append(byCategory[m.Category], m)
	}
	categories := make([]string, 0, len(byCategory))
	for cat := range byCategory {
		categories = append(categories, string(cat))
	}
	sort.Strings(categories)

	var b strings.Builder
	fmt.Fprintf(&b, "commands (prefix %s)", prefix)
	for _, cat := range categories {
		fmt.Fprintf(&b, "\n\n[%s]", cat)
		items := byCategory[command.Category(cat)]
		sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
		for _, m := range items {
			fmt.Fprintf(&b, "\n%s%s — %s", prefix, m.Name, m.Description)
		}
	}
	return b.String(), nil
}

func renderCommand(prefix string, m command.Metadata) string {
	var b strings.Builder
	name := prefix + m.Name
	if m.Usage != "" {
		name = prefix + m.Usage
	}
	fmt.Fprintf(&b, "%s\n%s", name, m.Description)
	if len(m.Aliases) > 0 {
		fmt.Fprintf(&b, "\naliases: %s", strings.Join(m.Aliases, ", "))
	}
	if m.OwnerOnly {
		b.WriteString("\nowner only")
	} else if m.AdminOnly {
		b.WriteString("\nadmin only")
	}
	if m.GroupOnly {
		b.WriteString("\ngroups only")
	}
	if m.Cooldown > 0 {
		fmt.Fprintf(&b, "\ncooldown: %s", m.Cooldown)
	}
	return b.String()
}

func pingHandler(c *Context) (string, error) {
	latency := time.Duration(0)
	if mt := c.Event.Message; mt != nil && !mt.Timestamp.IsZero() {
		if d := time.Since(mt.Timestamp); d > 0 {
			latency = d
		}
	}
	if latency > 0 {
		return fmt.Sprintf("pong (%s)", latency.Round(time.Millisecond)), nil
	}
	return "pong", nil
}

func statusHandler(c *Context) (string, error) {
	if c.Diagnostics == nil {
		return "status unavailable.", nil
	}
	st := c.Diagnostics.Snapshot()

	health := "ok"
	if !st.DBOK {
		health = "degraded (database)"
	}
	return fmt.Sprintf(
		"status: %s\nsessions: %d (%d connected)\nuptime: %s",
		health, st.Sessions, st.Connected, st.Uptime.Round(time.Second),
	), nil
}

func diagHandler(c *Context) (string, error) {
	if c.Diagnostics == nil {
		return "diagnostics unavailable.", nil
	}
	st := c.Diagnostics.Snapshot()

	return fmt.Sprintf(
		"version: %s (%s)\nuptime: %s\ngoroutines: %d\nheap: %.1f MiB\nevents: queued=%d processed=%d failed=%d dropped=%d\ndatabase: ok=%t",
		st.Version, st.Build, st.Uptime.Round(time.Second),
		st.Goroutines, float64(st.HeapBytes)/(1<<20),
		st.Queued, st.Processed, st.Failed, st.Dropped, st.DBOK,
	), nil
}
