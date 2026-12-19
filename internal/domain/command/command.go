// Package command defines transport-neutral command metadata, invocation and
// results. It must not import the WhatsApp adapter.
package command

import (
	"errors"
	"time"
)

// Role is the caller's authority level for one invocation.
type Role int

const (
	RoleUser Role = iota
	RoleAdmin
	RoleOwner
)

func (r Role) String() string {
	switch r {
	case RoleOwner:
		return "owner"
	case RoleAdmin:
		return "admin"
	default:
		return "user"
	}
}

// Category groups commands for help output and API listing.
type Category string

const (
	CategoryGeneral Category = "general"
	CategoryAdmin   Category = "admin"
)

// Metadata describes a command. Name is required and unique.
type Metadata struct {
	Name        string
	Aliases     []string
	Category    Category
	Description string
	Usage       string

	OwnerOnly bool
	AdminOnly bool
	GroupOnly bool

	// Cooldown is the minimum interval between accepted invocations of this
	// command by the same sender in the same chat. Zero means no cooldown.
	Cooldown time.Duration

	// Feature, when set, must be enabled for the command to run.
	Feature string
}

// Invocation is one parsed command call.
type Invocation struct {
	Metadata

	SessionID string
	Chat      string
	Sender    string
	IsGroup   bool
	Role      Role

	Args []string
	Raw  string
}

// Result is the structured outcome of handling one message.
type Result struct {
	Handled  bool
	Command  string
	Category Category
	Text     string
	Err      error
}

// Errors are internal control flow; routers map them to safe user text.
var (
	ErrNotCommand        = errors.New("not a command")
	ErrEmptyCommand      = errors.New("empty command")
	ErrUnterminatedQuote = errors.New("unterminated quoted argument")
	ErrBadEscape         = errors.New("dangling escape")
	ErrUnknownCommand    = errors.New("unknown command")
	ErrPermissionDenied  = errors.New("permission denied")
	ErrGroupOnly         = errors.New("group-only command")
	ErrDirectOnly        = errors.New("direct-chat-only command")
	ErrCooldown          = errors.New("command on cooldown")
	ErrDisabled          = errors.New("command disabled by feature flag")
	ErrUsage             = errors.New("invalid arguments")
	ErrPanic             = errors.New("command panicked")
)

// UserMessage maps an error to text safe to send to a WhatsApp user.
// Unrecognized errors become a generic message; they are never echoed.
func UserMessage(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrUnknownCommand):
		return "unknown command. send !help for the command list."
	case errors.Is(err, ErrPermissionDenied):
		return "you do not have permission to use this command."
	case errors.Is(err, ErrGroupOnly):
		return "this command only works in groups."
	case errors.Is(err, ErrDirectOnly):
		return "this command only works in direct chats."
	case errors.Is(err, ErrCooldown):
		return "slow down; this command is on cooldown."
	case errors.Is(err, ErrDisabled):
		return "this command is currently disabled."
	case errors.Is(err, ErrUsage):
		return "invalid arguments."
	case errors.Is(err, ErrPanic):
		return "command failed."
	default:
		return "command failed."
	}
}
