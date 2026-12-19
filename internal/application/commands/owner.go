package commands

import (
	"fmt"
	"strings"
	"time"

	"github.com/akane-bot/akane/internal/domain/command"
)

// SessionInfo is one safe session summary. No credentials or store paths.
type SessionInfo struct {
	ID    string
	State string
	JID   string
}

// SessionLister is an optional diagnostics capability. !sessions degrades to a
// count-only reply when the implementation does not provide it.
type SessionLister interface {
	Sessions() []SessionInfo
}

// RegisterOwner registers owner-only utilities.
func RegisterOwner(reg *Registry) error {
	return reg.Register(command.Metadata{
		Name:        "sessions",
		Aliases:     []string{"session"},
		Category:    command.CategoryAdmin,
		Description: "owner-only: list configured sessions and their state",
		Usage:       "sessions",
		OwnerOnly:   true,
		Cooldown:    5 * time.Second,
	}, sessionsHandler)
}

func sessionsHandler(c *Context) (string, error) {
	lister, ok := c.Diagnostics.(SessionLister)
	if !ok {
		return "session listing unavailable; use !status for counts.", nil
	}
	sessions := lister.Sessions()
	if len(sessions) == 0 {
		return "no sessions configured.", nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%d session(s):", len(sessions))
	for _, s := range sessions {
		fmt.Fprintf(&b, "\n- %s: %s", s.ID, s.State)
		if s.JID != "" {
			fmt.Fprintf(&b, " (%s)", s.JID)
		}
	}
	return b.String(), nil
}
