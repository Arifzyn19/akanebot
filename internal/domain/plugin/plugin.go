// Package plugin defines plugin manifests, permissions, lifecycle states and
// audit records. It is transport-neutral and never imports WhatsApp types.
package plugin

import "time"

// APIVersion is the host plugin API version this build implements.
const APIVersion = "1"

// MaxManifestBytes bounds a manifest document read from a plugin.
const MaxManifestBytes = 64 << 10

// Permission is a capability-scoped host privilege.
type Permission string

const (
	PermMessageSend         Permission = "message.send"
	PermMessageReadMetadata Permission = "message.read_metadata"
	PermGroupRead           Permission = "group.read"
	PermGroupManage         Permission = "group.manage"
	PermSessionRead         Permission = "session.read"
	PermSchedulerRegister   Permission = "scheduler.register"
)

// KnownPermissions is the closed allow-list. Unknown permissions are rejected
// instead of being ignored.
var KnownPermissions = map[Permission]bool{
	PermMessageSend:         true,
	PermMessageReadMetadata: true,
	PermGroupRead:           true,
	PermGroupManage:         true,
	PermSessionRead:         true,
	PermSchedulerRegister:   true,
}

// Manifest is the declared identity and privileges of a plugin.
type Manifest struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description,omitempty"`
	APIVersion  string `json:"api_version"`

	// Endpoint is the base URL for external plugins; empty for built-ins.
	Endpoint string `json:"endpoint,omitempty"`
	// Builtin marks compiled-in modules; set by the host, never by a manifest.
	Builtin bool `json:"-"`

	Capabilities []Permission `json:"capabilities,omitempty"`
	Permissions  []Permission `json:"permissions,omitempty"`

	// ConfigSchema is opaque JSON describing accepted configuration.
	ConfigSchema []byte `json:"config_schema,omitempty"`
	// Healthcheck is a path on the plugin serving /v1-compatible health JSON.
	Healthcheck string `json:"healthcheck,omitempty"`
}

// State is a plugin lifecycle state.
type State string

const (
	StateRegistered      State = "registered"
	StatePendingApproval State = "pending_approval"
	StateEnabled         State = "enabled"
	StateDisabled        State = "disabled"
	StateFailed          State = "failed"
)

// Status is the observable state of one plugin.
type Status struct {
	Manifest  Manifest
	State     State
	Reason    string
	Failures  int
	UpdatedAt time.Time
}

// AuditEvent records one privileged plugin operation. Actor is the operator or
// system component that caused it.
type AuditEvent struct {
	At       time.Time
	PluginID string
	Action   string
	Actor    string
	OK       bool
	Reason   string
}

// Grants is the host-side approval set checked on every privileged call.
type Grants map[Permission]bool

func (g Grants) Has(p Permission) bool { return g[p] }

// GrantsOf turns a manifest's permissions into a grant set (owner-approved).
func GrantsOf(m Manifest) Grants {
	g := make(Grants, len(m.Permissions))
	for _, p := range m.Permissions {
		g[p] = true
	}
	return g
}

// RequiresApproval reports whether any declared permission needs owner sign-off.
func RequiresApproval(m Manifest) bool { return len(m.Permissions) > 0 }
