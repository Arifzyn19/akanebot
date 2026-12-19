package commands

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/akane-bot/akane/internal/domain/command"
	"github.com/akane-bot/akane/internal/domain/group"
)

// Group moderation limits the command surface; the adapter enforces nothing
// beyond JID validity, so these checks are the policy.
const maxBanTargets = 5

// RegisterGroup registers group utilities. Every command is group-only; the
// bot must be a group admin to moderate.
func RegisterGroup(reg *Registry) error {
	mods := []struct {
		meta command.Metadata
		fn   Handler
	}{
		{
			meta: command.Metadata{
				Name: "ginfo", Aliases: []string{"groupinfo"}, Category: command.CategoryGeneral,
				Description: "show group subject and member count", Usage: "ginfo",
				GroupOnly: true, Cooldown: 5 * time.Second,
			},
			fn: ginfoHandler,
		},
		{
			meta: command.Metadata{
				Name: "gadmins", Category: command.CategoryGeneral,
				Description: "list group admins", Usage: "gadmins",
				GroupOnly: true, Cooldown: 5 * time.Second,
			},
			fn: gadminsHandler,
		},
		{
			meta: command.Metadata{
				Name: "kick", Aliases: []string{"ban"}, Category: command.CategoryAdmin,
				Description: "remove members (bot must be admin)", Usage: "kick @jid [@jid...]",
				AdminOnly: true, GroupOnly: true, Cooldown: 5 * time.Second,
			},
			fn: moderationHandler(group.ActionRemove),
		},
		{
			meta: command.Metadata{
				Name: "promote", Category: command.CategoryAdmin,
				Description: "promote members to admin (bot must be admin)", Usage: "promote @jid [@jid...]",
				AdminOnly: true, GroupOnly: true, Cooldown: 5 * time.Second,
			},
			fn: moderationHandler(group.ActionPromote),
		},
		{
			meta: command.Metadata{
				Name: "demote", Category: command.CategoryAdmin,
				Description: "demote admins (bot must be admin)", Usage: "demote @jid [@jid...]",
				AdminOnly: true, GroupOnly: true, Cooldown: 5 * time.Second,
			},
			fn: moderationHandler(group.ActionDemote),
		},
		{
			meta: command.Metadata{
				Name: "add", Category: command.CategoryAdmin,
				Description: "add members (bot must be admin)", Usage: "add @jid [@jid...]",
				AdminOnly: true, GroupOnly: true, Cooldown: 5 * time.Second,
			},
			fn: moderationHandler(group.ActionAdd),
		},
		{
			meta: command.Metadata{
				Name: "leave", Category: command.CategoryAdmin,
				Description: "bot leaves this group", Usage: "leave",
				OwnerOnly: true, GroupOnly: true, Cooldown: 10 * time.Second,
			},
			fn: leaveHandler,
		},
	}
	for _, m := range mods {
		if err := reg.Register(m.meta, m.fn); err != nil {
			return fmt.Errorf("register group command %q: %w", m.meta.Name, err)
		}
	}
	return nil
}

func requireGroups(c *Context) (GroupService, error) {
	if c.Groups == nil {
		return nil, fmt.Errorf("group support is not configured")
	}
	return c.Groups, nil
}

func ginfoHandler(c *Context) (string, error) {
	gs, err := requireGroups(c)
	if err != nil {
		return "", err
	}
	info, err := gs.Info(c, c.SessionID, c.Inv.Chat)
	if err != nil {
		return "", err
	}
	admins := 0
	for _, p := range info.Participants {
		if p.IsModerator() {
			admins++
		}
	}
	self, _ := group.ParticipantIn(info.Participants, info.SelfJID)
	role := "member"
	if self.IsModerator() {
		role = "admin"
	}
	return fmt.Sprintf("group: %s\nmembers: %d (%d admins)\nbot role: %s",
		sanitize(info.Subject), len(info.Participants), admins, role), nil
}

func gadminsHandler(c *Context) (string, error) {
	gs, err := requireGroups(c)
	if err != nil {
		return "", err
	}
	info, err := gs.Info(c, c.SessionID, c.Inv.Chat)
	if err != nil {
		return "", err
	}
	var admins []string
	for _, p := range info.Participants {
		if p.IsModerator() {
			admins = append(admins, p.JID)
		}
	}
	if len(admins) == 0 {
		return "no admins found.", nil
	}
	return fmt.Sprintf("%d admin(s):\n%s", len(admins), strings.Join(admins, "\n")), nil
}

func moderationHandler(action group.Action) Handler {
	return func(c *Context) (string, error) {
		gs, err := requireGroups(c)
		if err != nil {
			return "", err
		}
		targets := c.Inv.Args
		if len(targets) == 0 {
			return "", Usage(c.Inv.Usage)
		}
		if len(targets) > maxBanTargets {
			return "", Usage(fmt.Sprintf("at most %d participants per call", maxBanTargets))
		}

		info, err := gs.Info(c, c.SessionID, c.Inv.Chat)
		if err != nil {
			return "", err
		}
		self, _ := group.ParticipantIn(info.Participants, info.SelfJID)
		if !self.IsModerator() {
			return "", fmt.Errorf("the bot is not a group admin")
		}

		for _, target := range targets {
			if target == info.SelfJID {
				return "", fmt.Errorf("refusing to target the bot itself")
			}
			if p, ok := group.ParticipantIn(info.Participants, target); ok && p.IsSuperAdmin && action != group.ActionDemote {
				return "", fmt.Errorf("refusing to %s a group owner", action)
			}
		}

		ctx, cancel := context.WithTimeout(c, GroupLimits.Timeout)
		defer cancel()
		if err := gs.Update(ctx, c.SessionID, c.Inv.Chat, action, targets); err != nil {
			return "", err
		}
		return fmt.Sprintf("%s: %d participant(s) updated.", action, len(targets)), nil
	}
}

func leaveHandler(c *Context) (string, error) {
	gs, err := requireGroups(c)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(c, GroupLimits.Timeout)
	defer cancel()
	if err := gs.Leave(ctx, c.SessionID, c.Inv.Chat); err != nil {
		return "", err
	}
	return "left the group.", nil
}

// sanitize collapses control characters so group metadata cannot forge reply
// lines.
func sanitize(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) > 120 {
		s = string([]rune(s)[:120]) + "…"
	}
	return s
}
