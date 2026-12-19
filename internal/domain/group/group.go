// Package group defines transport-neutral group metadata and moderation types.
// It must not import the WhatsApp adapter.
package group

// Role is a participant's authority inside one group.
type Role string

const (
	RoleMember Role = "member"
	RoleAdmin  Role = "admin"
)

// Participant is one group member as seen by the host.
type Participant struct {
	JID          string
	IsAdmin      bool
	IsSuperAdmin bool
}

// Info is safe group metadata. No invite links, phone numbers or message
// content are included.
type Info struct {
	JID          string
	Subject      string
	Participants []Participant
	// SelfJID is the bot's own user JID; SelfAdmin reports whether it may
	// moderate this group.
	SelfJID   string
	SelfAdmin bool
}

// Action is a moderation change applied to participants.
type Action string

const (
	ActionAdd     Action = "add"
	ActionRemove  Action = "remove"
	ActionPromote Action = "promote"
	ActionDemote  Action = "demote"
)

// Valid reports whether the action is known.
func (a Action) Valid() bool {
	switch a {
	case ActionAdd, ActionRemove, ActionPromote, ActionDemote:
		return true
	}
	return false
}

// ParticipantIn finds a participant by JID.
func ParticipantIn(ps []Participant, jid string) (Participant, bool) {
	for _, p := range ps {
		if p.JID == jid {
			return p, true
		}
	}
	return Participant{}, false
}

// IsAdmin reports whether the participant may moderate.
func (p Participant) IsModerator() bool { return p.IsAdmin || p.IsSuperAdmin }
