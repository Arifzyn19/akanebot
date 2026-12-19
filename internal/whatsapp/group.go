package whatsapp

import (
	"context"
	"errors"
	"fmt"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

var (
	ErrNotGroup       = errors.New("chat is not a group")
	ErrBadParticipant = errors.New("invalid participant JID")
)

// GroupParticipant is one member of a group.
type GroupParticipant struct {
	JID          string
	IsAdmin      bool
	IsSuperAdmin bool
}

// GroupInfo is safe group metadata fetched from the server.
type GroupInfo struct {
	JID          string
	Subject      string
	Participants []GroupParticipant
}

// ParticipantAction is a moderation change.
type ParticipantAction string

const (
	ParticipantAdd     ParticipantAction = "add"
	ParticipantRemove  ParticipantAction = "remove"
	ParticipantPromote ParticipantAction = "promote"
	ParticipantDemote  ParticipantAction = "demote"
)

// GroupClient is implemented by clients that can read and moderate groups.
// GroupInfo also carries GroupName and GroupTopic changes in GroupEvent.
type GroupClient interface {
	GetGroupInfo(ctx context.Context, chat string) (GroupInfo, error)
	UpdateGroupParticipants(ctx context.Context, chat string, participants []string, action ParticipantAction) error
	LeaveGroup(ctx context.Context, chat string) error
}

func parseGroupJID(chat string) (types.JID, error) {
	jid, err := types.ParseJID(chat)
	if err != nil {
		return types.JID{}, fmt.Errorf("%w: %v", ErrBadJID, err)
	}
	if jid.Server != types.GroupServer {
		return types.JID{}, fmt.Errorf("%w: %s", ErrNotGroup, jid.Server)
	}
	return jid, nil
}

func parseParticipant(jid string) (types.JID, error) {
	parsed, err := types.ParseJID(jid)
	if err != nil || parsed.User == "" {
		return types.JID{}, fmt.Errorf("%w: %q", ErrBadParticipant, jid)
	}
	return parsed, nil
}

func (a *Adapter) GetGroupInfo(ctx context.Context, chat string) (GroupInfo, error) {
	jid, err := parseGroupJID(chat)
	if err != nil {
		return GroupInfo{}, err
	}
	info, err := a.cli.GetGroupInfo(ctx, jid)
	if err != nil {
		return GroupInfo{}, fmt.Errorf("get group info: %w", err)
	}

	out := GroupInfo{JID: info.JID.String(), Subject: info.Name, Participants: make([]GroupParticipant, 0, len(info.Participants))}
	for _, p := range info.Participants {
		out.Participants = append(out.Participants, GroupParticipant{
			JID:          p.JID.String(),
			IsAdmin:      p.IsAdmin,
			IsSuperAdmin: p.IsSuperAdmin,
		})
	}
	return out, nil
}

func (a *Adapter) UpdateGroupParticipants(ctx context.Context, chat string, participants []string, action ParticipantAction) error {
	jid, err := parseGroupJID(chat)
	if err != nil {
		return err
	}
	if len(participants) == 0 {
		return fmt.Errorf("%w: no participants", ErrBadParticipant)
	}
	change, err := participantChange(action)
	if err != nil {
		return err
	}
	targets := make([]types.JID, 0, len(participants))
	for _, p := range participants {
		parsed, err := parseParticipant(p)
		if err != nil {
			return err
		}
		targets = append(targets, parsed)
	}
	if _, err := a.cli.UpdateGroupParticipants(ctx, jid, targets, change); err != nil {
		return fmt.Errorf("update group participants: %w", err)
	}
	return nil
}

func participantChange(action ParticipantAction) (whatsmeow.ParticipantChange, error) {
	switch action {
	case ParticipantAdd:
		return whatsmeow.ParticipantChangeAdd, nil
	case ParticipantRemove:
		return whatsmeow.ParticipantChangeRemove, nil
	case ParticipantPromote:
		return whatsmeow.ParticipantChangePromote, nil
	case ParticipantDemote:
		return whatsmeow.ParticipantChangeDemote, nil
	default:
		return "", fmt.Errorf("%w: unsupported action %q", ErrBadParticipant, action)
	}
}

func (a *Adapter) LeaveGroup(ctx context.Context, chat string) error {
	jid, err := parseGroupJID(chat)
	if err != nil {
		return err
	}
	if err := a.cli.LeaveGroup(ctx, jid); err != nil {
		return fmt.Errorf("leave group: %w", err)
	}
	return nil
}
