package commands

import (
	"context"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/akane-bot/akane/internal/domain/command"
	"github.com/akane-bot/akane/internal/domain/event"
	"github.com/akane-bot/akane/internal/domain/group"
)

// Handler implements one command. The returned text is sent to the chat.
// Errors are mapped by the router; they are never shown raw.
type Handler func(*Context) (string, error)

// Middleware wraps handler execution. Calling next runs the remaining chain.
type Middleware func(*Context, Next) error

// Next advances the middleware chain.
type Next func() error

// Context is everything a command may touch: the normalized event, the session,
// the parsed invocation and narrow capability interfaces. Commands never see
// the transport, database pool or session manager.
type Context struct {
	context.Context
	Event     event.Event
	SessionID string
	Inv       command.Invocation

	// Reply sends text to the invoking chat through the messaging service.
	Reply func(ctx context.Context, text string) error
	// Diagnostics exposes read-only runtime status.
	Diagnostics Diagnostics

	// Prefix is the active command prefix; Commands lists visible metadata
	// for the caller's role.
	Prefix   string
	Commands []command.Metadata

	// Groups is nil when group support is not configured.
	Groups GroupService
	// Automation is nil when the scheduler is not configured.
	Automation AutomationService
}

// AutomationService is the narrow job capability exposed to commands.
// Implementations validate payloads and enforce limits; commands never see
// the job store or worker pool.
type AutomationService interface {
	Schedule(ctx context.Context, sessionID, chat, sender string, args []string) (string, error)
	CancelJob(ctx context.Context, id string) (bool, error)
	JobStatus(ctx context.Context, id string) (string, error)
}

// Replier is the outbound capability used by command replies.
type Replier interface {
	Reply(ctx context.Context, sessionID, chat, text string) error
}

// QuotedReplier is an optional Replier enhancement: the reply quotes the
// message it answers. Implementations fall back to a plain reply.
type QuotedReplier interface {
	ReplyQuoted(ctx context.Context, sessionID, chat, text, quoteID, quoteSender string) error
}

// GroupService is the group capability: read metadata and, only when the
// caller is an admin, moderate participants.
type GroupService interface {
	Info(ctx context.Context, sessionID, chat string) (group.Info, error)
	Update(ctx context.Context, sessionID, chat string, action group.Action, participants []string) error
	Leave(ctx context.Context, sessionID, chat string) error
}

// GroupLimits bounds one moderation call.
var GroupLimits = struct {
	MaxParticipants int
	Timeout         time.Duration
}{
	MaxParticipants: 10,
	Timeout:         15 * time.Second,
}

// Diagnostics is a read-only status capability.
type Diagnostics interface {
	Snapshot() Status
}

// Status is the capability-safe subset of runtime state.
type Status struct {
	Version    string
	Build      string
	Uptime     time.Duration
	Sessions   int
	Connected  int
	DBOK       bool
	Queued     int
	Processed  uint64
	Failed     uint64
	Dropped    uint64
	Goroutines int
	HeapBytes  uint64
}

// RoleResolver maps a sender to a role.
type RoleResolver interface {
	Role(sessionID, sender string) command.Role
}

// Flags reports whether a named feature flag is enabled.
type Flags interface {
	Enabled(name string) bool
}

// FlagsMap is a static flag set.
type FlagsMap map[string]bool

func (f FlagsMap) Enabled(name string) bool { return f[name] }

// Config tunes the framework.
type Config struct {
	Prefix string
	// MaxArgs limits parsed arguments; extra arguments are rejected.
	MaxArgs int
	// MaxCooldownEntries bounds cooldown memory.
	MaxCooldownEntries int
	// MaxReplyRunes caps outbound reply length.
	MaxReplyRunes int
	// Middleware runs after the built-in chain, in order.
	Middleware []Middleware
}

func (c Config) withDefaults() Config {
	if c.Prefix == "" {
		c.Prefix = DefaultPrefix
	}
	if c.MaxArgs <= 0 {
		c.MaxArgs = 32
	}
	if c.MaxCooldownEntries <= 0 {
		c.MaxCooldownEntries = 4096
	}
	if c.MaxReplyRunes <= 0 {
		c.MaxReplyRunes = 4000
	}
	return c
}

// Service parses, authorizes and runs commands.
type Service struct {
	cfg        Config
	reg        *Registry
	roles      RoleResolver
	flags      Flags
	cd         *cooldown
	reply      Replier
	diag       Diagnostics
	groups     GroupService
	automation AutomationService
	log        *slog.Logger
}

func New(reg *Registry, roles RoleResolver, flags Flags, reply Replier, diag Diagnostics, cfg Config, log *slog.Logger) *Service {
	return NewWithGroups(reg, roles, flags, reply, diag, nil, cfg, log)
}

// NewWithGroups is New plus the optional group capability.
func NewWithGroups(reg *Registry, roles RoleResolver, flags Flags, reply Replier, diag Diagnostics, groups GroupService, cfg Config, log *slog.Logger) *Service {
	return NewWithCapabilities(reg, roles, flags, reply, diag, groups, nil, cfg, log)
}

// NewWithCapabilities adds optional group and automation capabilities.
func NewWithCapabilities(reg *Registry, roles RoleResolver, flags Flags, reply Replier, diag Diagnostics, groups GroupService, automation AutomationService, cfg Config, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	if flags == nil {
		flags = FlagsMap{}
	}
	cfg = cfg.withDefaults()
	return &Service{
		cfg:        cfg,
		reg:        reg,
		roles:      roles,
		flags:      flags,
		cd:         newCooldown(cfg.MaxCooldownEntries),
		reply:      reply,
		diag:       diag,
		groups:     groups,
		automation: automation,
		log:        log,
	}
}

// Prefix returns the configured command prefix.
func (s *Service) Prefix() string { return s.cfg.Prefix }

// Registry exposes read-only metadata listing (used by !help and the API).
func (s *Service) Registry() *Registry { return s.reg }

// Handle parses and runs one inbound message. A nil error with Handled=false
// means the message was not a command.
func (s *Service) Handle(ctx context.Context, sessionID string, msg event.Message) (command.Result, error) {
	if msg.IsFromMe || msg.Type != event.MessageText || strings.TrimSpace(msg.Text) == "" {
		return command.Result{}, nil
	}

	parsed, err := Parse(s.cfg.Prefix, msg.Text)
	if err != nil {
		if err == command.ErrNotCommand {
			return command.Result{}, nil
		}
		return s.fail("", "", err), nil
	}
	if len(parsed.Args) > s.cfg.MaxArgs {
		return s.fail(parsed.Name, "", Usage("too many arguments")), nil
	}

	e, ok := s.reg.Lookup(parsed.Name)
	if !ok {
		return s.fail(parsed.Name, "", command.ErrUnknownCommand), nil
	}

	role := command.RoleUser
	if s.roles != nil {
		role = s.roles.Role(sessionID, msg.Sender)
	}

	inv := command.Invocation{
		Metadata:  e.meta,
		SessionID: sessionID,
		Chat:      msg.Chat,
		Sender:    msg.Sender,
		IsGroup:   msg.IsGroup,
		Role:      role,
		Args:      parsed.Args,
		Raw:       msg.Text,
	}

	c := &Context{
		Context:     ctx,
		Event:       event.Event{Kind: event.KindMessage, SessionID: sessionID, Message: &msg},
		SessionID:   sessionID,
		Inv:         inv,
		Reply:       s.replier(sessionID, msg.Chat, msg.ID, msg.Sender),
		Diagnostics: s.diag,
		Groups:      s.groups,
		Automation:  s.automation,
		Prefix:      s.cfg.Prefix,
		Commands:    s.visible(role),
	}

	text, err := s.runSafe(c, e.handler)
	if err != nil {
		s.log.Info("command failed", "command", inv.Name, "session", sessionID, "role", role.String(), "error", err)
		res := s.fail(inv.Name, inv.Category, err)
		if usage, ok := UsageOf(err); ok {
			res.Text = command.UserMessage(command.ErrUsage) + " usage: " + usage
		}
		return res, nil
	}
	return command.Result{
		Handled:  true,
		Command:  inv.Name,
		Category: inv.Category,
		Text:     s.clamp(text),
	}, nil
}

// runSafe runs the chain and converts a handler panic into a safe error so one
// bad command cannot kill a dispatcher worker.
func (s *Service) runSafe(c *Context, h Handler) (text string, err error) {
	defer func() {
		if r := recover(); r != nil {
			s.log.Error("command panicked", "command", c.Inv.Name, "panic", r)
			text, err = "", command.ErrPanic
		}
	}()
	return s.run(c, h)
}

// run executes the middleware chain: role gating, group-only, feature flag,
// cooldown, then configured middleware, then the handler.
func (s *Service) run(c *Context, h Handler) (string, error) {
	chain := []Middleware{
		mwVisible,
		mwGroupOnly,
		s.mwFeature,
		s.mwCooldown,
	}
	chain = append(chain, s.cfg.Middleware...)

	var text string
	var runErr error
	next := Next(func() error {
		text, runErr = h(c)
		return runErr
	})
	for i := len(chain) - 1; i >= 0; i-- {
		mw, n := chain[i], next
		next = func() error { return mw(c, n) }
	}
	return text, next()
}

func mwVisible(c *Context, next Next) error {
	if !Visible(c.Inv.Metadata, c.Inv.Role) {
		return command.ErrPermissionDenied
	}
	return next()
}

func mwGroupOnly(c *Context, next Next) error {
	if c.Inv.GroupOnly && !c.Inv.IsGroup {
		return command.ErrGroupOnly
	}
	return next()
}

func (s *Service) mwFeature(c *Context, next Next) error {
	if c.Inv.Feature != "" && !s.flags.Enabled(c.Inv.Feature) {
		return command.ErrDisabled
	}
	return next()
}

func (s *Service) mwCooldown(c *Context, next Next) error {
	key := c.Inv.SessionID + "|" + c.Inv.Chat + "|" + c.Inv.Sender + "|" + c.Inv.Name
	if ok, _ := s.cd.Allow(key, c.Inv.Cooldown); !ok {
		return command.ErrCooldown
	}
	return next()
}

// replier binds the outbound capability to one session and chat. When the
// Replier supports quoting and the triggering message has an id, the reply
// quotes it so the chat shows what is being answered.
func (s *Service) replier(sessionID, chat, quoteID, quoteSender string) func(context.Context, string) error {
	if s.reply == nil {
		return func(context.Context, string) error { return nil }
	}
	return func(ctx context.Context, text string) error {
		text = s.clamp(text)
		if qr, ok := s.reply.(QuotedReplier); ok && quoteID != "" {
			return qr.ReplyQuoted(ctx, sessionID, chat, text, quoteID, quoteSender)
		}
		return s.reply.Reply(ctx, sessionID, chat, text)
	}
}

func (s *Service) visible(role command.Role) []command.Metadata {
	all := s.reg.List()
	out := make([]command.Metadata, 0, len(all))
	for _, m := range all {
		if Visible(m, role) {
			out = append(out, m)
		}
	}
	return out
}

func (s *Service) fail(name string, category command.Category, err error) command.Result {
	return command.Result{
		Handled:  true,
		Command:  name,
		Category: category,
		Text:     command.UserMessage(err),
		Err:      err,
	}
}

func (s *Service) clamp(text string) string {
	if utf8.RuneCountInString(text) <= s.cfg.MaxReplyRunes {
		return text
	}
	runes := []rune(text)
	return string(runes[:s.cfg.MaxReplyRunes])
}
