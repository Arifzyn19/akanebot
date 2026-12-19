// Package httpapi wires the public HTTP surface: REST under /api/v1 plus the
// WebSocket event stream. Handlers depend on narrow application capabilities,
// never on infrastructure repositories.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/akane-bot/akane/internal/application/apikeys"
)

// Pinger is the minimal database dependency for readiness.
type Pinger interface {
	Ping(context.Context) error
}

// Sessions is the session capability exposed by the API.
type Sessions interface {
	List() []Session
	Create(ctx context.Context) (Session, error)
	Get(id string) (Session, bool)
	Connect(ctx context.Context, id string) (Session, error)
	Disconnect(id string) (Session, error)
	Remove(ctx context.Context, id string) error
	Pairing(id string) (Pairing, error)
}

// Session is the API-safe session shape. No store paths or credentials.
type Session struct {
	ID    string `json:"id"`
	State string `json:"state"`
	JID   string `json:"jid,omitempty"`
	Since string `json:"since,omitempty"`
}

// Pairing is the narrowly scoped pairing state returned to an authorized
// caller. Code is a QR payload and must never be logged.
type Pairing struct {
	Code string `json:"code,omitempty"`
	Done bool   `json:"done"`
}

// Messages is the outbound messaging capability.
type Messages interface {
	SendText(ctx context.Context, sessionID, chat, text, idemKey string) (MessageResult, error)
}

// MessageResult is the safe send outcome.
type MessageResult struct {
	MessageID string `json:"message_id"`
	SentAt    string `json:"sent_at"`
}

// Groups is the group capability.
type Groups interface {
	List(ctx context.Context, sessionID string) ([]GroupInfo, error)
	Info(ctx context.Context, sessionID, groupJID string) (GroupInfo, error)
	Update(ctx context.Context, sessionID, groupJID, action string, participants []string) error
	Leave(ctx context.Context, sessionID, groupJID string) error
}

// GroupInfo is safe group metadata.
type GroupInfo struct {
	JID          string   `json:"jid"`
	Subject      string   `json:"subject"`
	Participants []string `json:"participants,omitempty"`
}

// Plugins is the plugin management capability.
type Plugins interface {
	List() []PluginStatus
	Get(id string) (PluginStatus, bool)
	Enable(ctx context.Context, id, actor string) error
	Disable(ctx context.Context, id, actor, reason string) error
	Reload(ctx context.Context, id, actor string) error
}

// PluginStatus is the API-safe plugin shape.
type PluginStatus struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Version  string `json:"version"`
	State    string `json:"state"`
	Reason   string `json:"reason,omitempty"`
	Builtin  bool   `json:"builtin"`
	Failures int    `json:"failures,omitempty"`
}

// Commands is the command listing capability.
type Commands interface {
	Prefix() string
	List() []CommandInfo
}

// CommandInfo mirrors command metadata without handlers.
type CommandInfo struct {
	Name        string   `json:"name"`
	Aliases     []string `json:"aliases,omitempty"`
	Category    string   `json:"category"`
	Description string   `json:"description"`
	Usage       string   `json:"usage,omitempty"`
	OwnerOnly   bool     `json:"owner_only,omitempty"`
	AdminOnly   bool     `json:"admin_only,omitempty"`
	GroupOnly   bool     `json:"group_only,omitempty"`
}

// SettingsStore is the settings capability.
type SettingsStore interface {
	All() map[string]json.RawMessage
	Patch(ctx context.Context, changes map[string]json.RawMessage) error
}

// Jobs is the automation capability. Handlers only see validated operations;
// the job store and worker pool stay below this boundary.
type Jobs interface {
	Schedule(ctx context.Context, in JobSchedule) (string, error)
	Cancel(ctx context.Context, id string) (bool, error)
	Get(ctx context.Context, id string) (JobView, error)
	List(ctx context.Context, state string, limit int) ([]JobView, error)
}

// JobSchedule is a validated API scheduling request.
type JobSchedule struct {
	SessionID      string    `json:"session_id"`
	Chat           string    `json:"chat"`
	Text           string    `json:"text"`
	RunAt          time.Time `json:"run_at"`
	IdempotencyKey string    `json:"idempotency_key,omitempty"`
}

// JobView is the API-safe job shape.
type JobView struct {
	ID             string `json:"id"`
	Kind           string `json:"kind"`
	State          string `json:"state"`
	Attempts       int    `json:"attempts"`
	MaxAttempts    int    `json:"max_attempts"`
	RunAt          string `json:"run_at"`
	SessionID      string `json:"session_id,omitempty"`
	IdempotencyKey string `json:"idempotency_key,omitempty"`
	LastError      string `json:"last_error,omitempty"`
	CreatedAt      string `json:"created_at"`
	FinishedAt     string `json:"finished_at,omitempty"`
}

// EventSource is the WebSocket fan-out.
type EventSource interface {
	Subscribe(topics []string) (Subscription, error)
}

// Subscription streams envelopes until closed.
type Subscription interface {
	Events() <-chan Envelope
	Topics() []string
	Close()
}

// Envelope is the WebSocket wire shape.
type Envelope struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	SessionID  string `json:"session_id"`
	OccurredAt string `json:"occurred_at"`
	Data       any    `json:"data"`
	Version    string `json:"version"`
}

// Ticket is a short-lived WebSocket credential minted by the API.
type Ticket struct {
	Value     string
	ExpiresAt time.Time
	Topics    []string
}

// Tickets stores one-time WebSocket tickets in memory. It is safe for
// concurrent use.
type Tickets struct {
	ttl time.Duration
	now func() time.Time

	lock    sync.Mutex
	entries map[string]ticketEntry
}

type ticketEntry struct {
	topics    []string
	expiresAt time.Time
}

func NewTickets(ttl time.Duration) *Tickets {
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	return &Tickets{ttl: ttl, now: time.Now, entries: map[string]ticketEntry{}}
}

// Deps is everything the API needs. Optional capabilities may be nil; their
// routes then return 503 rather than panicking.
type Deps struct {
	Log         *slog.Logger
	DB          Pinger
	Version     string
	APIKeys     *apikeys.Service
	Sessions    Sessions
	Messages    Messages
	Groups      Groups
	Plugins     Plugins
	Commands    Commands
	Settings    SettingsStore
	Events      EventSource
	Tickets     *Tickets
	Jobs        Jobs
	Metrics     MetricsSource
	APIKeyAdmin APIKeyAdmin
	Audit       Auditor
	// CORSOrigins are extra exact origins (e.g. the deployed dashboard).
	CORSOrigins []string
}

// Auditor records privileged operations. Entries carry IDs and outcomes, not
// payloads; the implementation redacts and bounds them.
type Auditor interface {
	Log(action, actor, resource, outcome, detail string)
}

// Server is the API handler.
type Server struct {
	deps Deps
	mux  *http.ServeMux
}

// New mounts operational endpoints and the /api/v1 surface.
func New(deps Deps) *Server {
	if deps.Log == nil {
		deps.Log = slog.Default()
	}
	if deps.Tickets == nil {
		deps.Tickets = NewTickets(30 * time.Second)
	}
	s := &Server{deps: deps, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.deps.CORSOrigins != nil {
		setAllowedOrigins(s.deps.CORSOrigins)
		s.deps.CORSOrigins = nil // once is enough; the map is global
	}
	cors(s.mux).ServeHTTP(w, r)
}

func (s *Server) routes() {
	m := s.mux

	// Operational endpoints stay outside /api/v1 and are unauthenticated.
	m.HandleFunc("GET /health/live", s.healthLive)
	m.HandleFunc("GET /health/ready", s.healthReady)
	m.HandleFunc("GET /version", s.version)
	m.HandleFunc("GET /metrics", s.metrics)

	// Auth entry points.
	m.Handle("POST /api/v1/events/ticket", s.authed(apikeys.ScopeEventsRead, s.mintTicket))

	// Sessions.
	m.Handle("GET /api/v1/sessions", s.authed(apikeys.ScopeSessionsRead, s.listSessions))
	m.Handle("POST /api/v1/sessions", s.authed(apikeys.ScopeSessionsWrite, s.createSession))
	m.Handle("GET /api/v1/sessions/{sessionID}", s.authed(apikeys.ScopeSessionsRead, s.getSession))
	m.Handle("POST /api/v1/sessions/{sessionID}/connect", s.authed(apikeys.ScopeSessionsWrite, s.connectSession))
	m.Handle("POST /api/v1/sessions/{sessionID}/disconnect", s.authed(apikeys.ScopeSessionsWrite, s.disconnectSession))
	m.Handle("DELETE /api/v1/sessions/{sessionID}", s.authed(apikeys.ScopeSessionsWrite, s.deleteSession))
	// Pairing payloads are QR codes: narrow scope, never logged.
	m.Handle("GET /api/v1/sessions/{sessionID}/pairing", s.authed(apikeys.ScopeSessionsWrite, s.getPairing))

	// Messages.
	m.Handle("POST /api/v1/sessions/{sessionID}/messages", s.authed(apikeys.ScopeMessagesSend, s.sendMessage))

	// Groups.
	m.Handle("GET /api/v1/sessions/{sessionID}/groups", s.authed(apikeys.ScopeGroupsRead, s.listGroups))
	m.Handle("GET /api/v1/sessions/{sessionID}/groups/{groupJID}", s.authed(apikeys.ScopeGroupsRead, s.getGroup))
	m.Handle("POST /api/v1/sessions/{sessionID}/groups/{groupJID}/actions", s.authed(apikeys.ScopeGroupsRead, s.groupAction))

	// Plugins.
	m.Handle("GET /api/v1/plugins", s.authed(apikeys.ScopePluginsRead, s.listPlugins))
	m.Handle("GET /api/v1/plugins/{pluginID}", s.authed(apikeys.ScopePluginsRead, s.getPlugin))
	m.Handle("POST /api/v1/plugins/{pluginID}/enable", s.authed(apikeys.ScopePluginsManage, s.enablePlugin))
	m.Handle("POST /api/v1/plugins/{pluginID}/disable", s.authed(apikeys.ScopePluginsManage, s.disablePlugin))
	m.Handle("POST /api/v1/plugins/{pluginID}/reload", s.authed(apikeys.ScopePluginsManage, s.reloadPlugin))

	// Commands and settings.
	m.Handle("GET /api/v1/commands", s.authed(apikeys.ScopeSettingsRead, s.listCommands))
	m.Handle("GET /api/v1/settings", s.authed(apikeys.ScopeSettingsRead, s.getSettings))
	m.Handle("PATCH /api/v1/settings", s.authed(apikeys.ScopeSettingsWrite, s.patchSettings))

	// API key management (admin:key scope).
	m.Handle("GET /api/v1/keys", s.authed(apikeys.ScopeSettingsRead, s.listAPIKeys))
	m.Handle("POST /api/v1/keys", s.authed(apikeys.ScopeSettingsWrite, s.createAPIKey))
	m.Handle("POST /api/v1/keys/{keyID}/rotate", s.authed(apikeys.ScopeSettingsWrite, s.rotateAPIKey))
	m.Handle("DELETE /api/v1/keys/{keyID}", s.authed(apikeys.ScopeSettingsWrite, s.revokeAPIKey))

	// Automation jobs.
	m.Handle("POST /api/v1/jobs", s.authed(apikeys.ScopeMessagesSend, s.createJob))
	m.Handle("GET /api/v1/jobs", s.authed(apikeys.ScopeMessagesSend, s.listJobs))
	m.Handle("GET /api/v1/jobs/{jobID}", s.authed(apikeys.ScopeMessagesSend, s.getJob))
	m.Handle("POST /api/v1/jobs/{jobID}/cancel", s.authed(apikeys.ScopeMessagesSend, s.cancelJob))

	// WebSocket event stream.
	m.HandleFunc("GET /api/v1/events", s.serveEvents)
}

// audit records one privileged operation when an auditor is configured.
func (s *Server) audit(r *http.Request, k key, action, resource, outcome, detail string) {
	if s.deps.Audit == nil {
		return
	}
	s.deps.Audit.Log(action, "api:"+k.ID, resource, outcome, detail)
}

// authed wraps a handler with bearer authentication and scope enforcement.
func (s *Server) authed(scope apikeys.Scope, h handlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, err := s.deps.APIKeys.Authenticate(r.Context(), bearerToken(r))
		if err != nil {
			s.writeError(w, r, http.StatusUnauthorized, "unauthorized", "invalid or missing API key")
			return
		}
		if !key.HasScope(scope) {
			s.writeError(w, r, http.StatusForbidden, "forbidden", "API key lacks the required scope")
			return
		}
		ctx := context.WithValue(r.Context(), keyContext{}, key)
		h(w, r.WithContext(ctx), key)
	})
}

type handlerFunc func(w http.ResponseWriter, r *http.Request, key apikeys.Key)

type keyContext struct{}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(h) > len(prefix) && strings.EqualFold(h[:len(prefix)], prefix) {
		return strings.TrimSpace(h[len(prefix):])
	}
	return ""
}

// errorBody is the standard error envelope.
type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
}

// writeError emits the standard envelope. Internal details are never included.
func (s *Server) writeError(w http.ResponseWriter, r *http.Request, status int, code, msg string) {
	writeJSON(w, status, errorBody{Error: errorDetail{Code: code, Message: msg, RequestID: requestID(r)}})
}

var requestSeq atomic.Uint64

// requestID echoes a caller-supplied id or generates one, so every error
// envelope is correlatable without trusting unbounded input.
func requestID(r *http.Request) string {
	if id := r.Header.Get("X-Request-Id"); id != "" && len(id) <= 64 {
		return id
	}
	return "req-" + strconv.FormatUint(requestSeq.Add(1), 10)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
