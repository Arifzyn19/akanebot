package commands

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/akane-bot/akane/internal/domain/command"
)

// RegisterUtility registers offline helper commands (no credentials needed).
func RegisterUtility(reg *Registry) error {
	cmds := []struct {
		meta command.Metadata
		fn   Handler
	}{
		{
			meta: command.Metadata{
				Name: "time", Aliases: []string{"now"}, Category: command.CategoryGeneral,
				Description: "show server UTC time or convert a unix timestamp", Usage: "time [unix]",
				Cooldown: 2 * time.Second,
			},
			fn: timeHandler,
		},
		{
			meta: command.Metadata{
				Name: "len", Category: command.CategoryGeneral,
				Description: "count characters and bytes of text", Usage: "len <text>",
				Cooldown: 2 * time.Second,
			},
			fn: lenHandler,
		},
	}
	for _, m := range cmds {
		if err := reg.Register(m.meta, m.fn); err != nil {
			return fmt.Errorf("register utility %q: %w", m.meta.Name, err)
		}
	}
	return nil
}

func timeHandler(c *Context) (string, error) {
	if len(c.Inv.Args) == 0 {
		now := time.Now().UTC()
		return fmt.Sprintf("server time: %s (unix %d)", now.Format(time.RFC3339), now.Unix()), nil
	}
	if len(c.Inv.Args) > 1 {
		return "", Usage(c.Inv.Usage)
	}
	n, err := strconv.ParseInt(c.Inv.Args[0], 10, 64)
	if err != nil {
		return "", Usage(c.Inv.Usage)
	}
	t := time.Unix(n, 0).UTC()
	return fmt.Sprintf("%s (unix %d)", t.Format(time.RFC3339), t.Unix()), nil
}

func lenHandler(c *Context) (string, error) {
	if len(c.Inv.Args) == 0 {
		return "", Usage(c.Inv.Usage)
	}
	text := strings.Join(c.Inv.Args, " ")
	return fmt.Sprintf("%d characters, %d bytes", len([]rune(text)), len(text)), nil
}
