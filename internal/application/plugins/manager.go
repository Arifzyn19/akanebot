package plugins

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/akane-bot/akane/internal/domain/plugin"
)

var (
	ErrNotFound      = errors.New("plugin not found")
	ErrDuplicate     = errors.New("plugin already registered")
	ErrNotApproved   = errors.New("plugin permissions are not owner-approved")
	ErrNotExternal   = errors.New("built-in plugin cannot be reloaded")
	ErrState         = errors.New("invalid plugin state for this operation")
	ErrEndpointMatch = errors.New("manifest endpoint does not match the configured endpoint")
)

// Module is a compiled-in plugin with an explicit lifecycle.
type Module interface {
	Manifest() plugin.Manifest
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
	Health(ctx context.Context) error
}

// Config tunes health monitoring and client limits for all plugins.
type Config struct {
	HealthInterval   time.Duration
	FailureThreshold int
	Client           ClientConfig
}

func (c Config) withDefaults() Config {
	if c.HealthInterval <= 0 {
		c.HealthInterval = 30 * time.Second
	}
	if c.FailureThreshold <= 0 {
		c.FailureThreshold = 3
	}
	return c
}

type entry struct {
	manifest plugin.Manifest
	module   Module
	client   *Client

	state    plugin.State
	reason   string
	failures int
	updated  time.Time
}

// Manager owns both built-in modules and external plugin clients. It is the
// only component allowed to change plugin state.
type Manager struct {
	cfg      Config
	log      *slog.Logger
	approved map[string]bool

	mu      sync.Mutex
	entries map[string]*entry
	now     func() time.Time

	auditMu sync.Mutex
	audit   func(plugin.AuditEvent)
}

func NewManager(cfg Config, approved []string, log *slog.Logger) *Manager {
	if log == nil {
		log = slog.Default()
	}
	ok := make(map[string]bool, len(approved))
	for _, id := range approved {
		ok[id] = true
	}
	return &Manager{
		cfg:      cfg.withDefaults(),
		log:      log,
		approved: ok,
		entries:  make(map[string]*entry),
		now:      time.Now,
	}
}

// SetAudit installs an audit sink in addition to structured logging.
func (m *Manager) SetAudit(fn func(plugin.AuditEvent)) {
	m.auditMu.Lock()
	m.audit = fn
	m.auditMu.Unlock()
}

func (m *Manager) record(e plugin.AuditEvent, action, actor, id, reason string, ok bool) {
	e.At = m.now()
	e.Action = action
	e.Actor = actor
	e.PluginID = id
	e.Reason = reason
	e.OK = ok
	m.log.Info("plugin audit",
		"plugin", id, "action", action, "actor", actor, "ok", ok, "reason", reason)
	m.auditMu.Lock()
	sink := m.audit
	m.auditMu.Unlock()
	if sink != nil {
		sink(e)
	}
}

// RegisterBuiltin adds a compiled-in module. Its permissions are inherent to
// the binary and do not require approval.
func (m *Manager) RegisterBuiltin(ctx context.Context, mod Module) error {
	if mod == nil {
		return fmt.Errorf("%w: nil module", ErrInvalidManifest)
	}
	man := mod.Manifest()
	man.Builtin = true
	man.Endpoint = ""
	if err := ValidateManifest(man); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.entries[man.ID]; exists {
		return fmt.Errorf("%w: %s", ErrDuplicate, man.ID)
	}
	m.entries[man.ID] = &entry{
		manifest: man,
		module:   mod,
		state:    plugin.StateRegistered,
		updated:  m.now(),
	}
	return nil
}

// RegisterExternal fetches and validates a manifest from endpoint.
func (m *Manager) RegisterExternal(ctx context.Context, endpoint string) (plugin.Manifest, error) {
	var zero plugin.Manifest
	if err := validateEndpoint(endpoint); err != nil {
		return zero, err
	}
	client := NewClient(endpoint, m.cfg.Client)
	man, err := client.FetchManifest(ctx)
	if err != nil {
		return zero, err
	}
	if man.Endpoint == "" {
		man.Endpoint = endpoint
	} else if man.Endpoint != endpoint {
		return zero, fmt.Errorf("%w: manifest %q, configured %q", ErrEndpointMatch, man.Endpoint, endpoint)
	}
	man.Builtin = false
	if err := ValidateManifest(man); err != nil {
		return zero, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.entries[man.ID]; exists {
		return zero, fmt.Errorf("%w: %s", ErrDuplicate, man.ID)
	}

	state := plugin.StateRegistered
	reason := ""
	if plugin.RequiresApproval(man) && !m.approved[man.ID] {
		state = plugin.StatePendingApproval
		reason = "privileged permissions require owner approval"
	}
	m.entries[man.ID] = &entry{
		manifest: man,
		client:   client,
		state:    state,
		reason:   reason,
		updated:  m.now(),
	}
	return man, nil
}

// Approve grants or revokes owner approval for a plugin's permissions.
func (m *Manager) Approve(id, actor string, approved bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	e, ok := m.entries[id]
	if !ok {
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	m.approved[id] = approved
	if approved {
		if e.state == plugin.StatePendingApproval {
			e.state = plugin.StateRegistered
			e.reason = ""
		}
	} else if e.state == plugin.StateEnabled || e.state == plugin.StateRegistered {
		e.state = plugin.StatePendingApproval
		e.reason = "approval revoked"
	}
	e.updated = m.now()
	m.record(plugin.AuditEvent{}, "approve", actor, id, "", approved)
	return nil
}

// Enable starts a built-in module or probes an external plugin, then marks it
// enabled. Failures are contained: state becomes failed, the call returns error.
func (m *Manager) Enable(ctx context.Context, id, actor string) error {
	m.mu.Lock()
	e, ok := m.entries[id]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	if e.state == plugin.StatePendingApproval {
		m.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrNotApproved, id)
	}
	if e.state == plugin.StateEnabled {
		m.mu.Unlock()
		return nil
	}
	mod, client, man := e.module, e.client, e.manifest
	m.mu.Unlock()

	var err error
	switch {
	case man.Builtin:
		err = mod.Start(ctx)
	case client != nil:
		err = client.Health(ctx, man.Healthcheck)
	default:
		err = fmt.Errorf("%w: no runtime for %s", ErrState, id)
	}

	m.mu.Lock()
	if err != nil {
		e.state = plugin.StateFailed
		e.reason = "enable failed"
		e.failures++
		e.updated = m.now()
		m.mu.Unlock()
		m.record(plugin.AuditEvent{}, "enable", actor, id, "enable failed", false)
		return fmt.Errorf("enable plugin %s: %w", id, err)
	}
	e.state = plugin.StateEnabled
	e.reason = ""
	e.failures = 0
	e.updated = m.now()
	m.mu.Unlock()
	m.record(plugin.AuditEvent{}, "enable", actor, id, "", true)
	return nil
}

// Disable stops a plugin and records why.
func (m *Manager) Disable(ctx context.Context, id, actor, reason string) error {
	m.mu.Lock()
	e, ok := m.entries[id]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	mod, wasEnabled := e.module, e.state == plugin.StateEnabled
	m.mu.Unlock()

	var err error
	if wasEnabled && mod != nil {
		err = mod.Stop(ctx)
	}

	m.mu.Lock()
	e.state = plugin.StateDisabled
	e.reason = reason
	e.updated = m.now()
	m.mu.Unlock()
	m.record(plugin.AuditEvent{}, "disable", actor, id, reason, err == nil)
	return err
}

// Reload re-reads an external plugin manifest and revalidates permissions.
func (m *Manager) Reload(ctx context.Context, id, actor string) error {
	m.mu.Lock()
	e, ok := m.entries[id]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	client, man := e.client, e.manifest
	m.mu.Unlock()

	if client == nil || man.Builtin {
		return fmt.Errorf("%w: %s", ErrNotExternal, id)
	}

	updated, err := client.FetchManifest(ctx)
	if err != nil {
		return fmt.Errorf("reload plugin %s: %w", id, err)
	}
	updated.Builtin = false
	if updated.ID != man.ID {
		return fmt.Errorf("%w: id changed from %q to %q", ErrInvalidManifest, man.ID, updated.ID)
	}
	updated.Endpoint = man.Endpoint
	if err := ValidateManifest(updated); err != nil {
		return err
	}

	m.mu.Lock()
	if plugin.RequiresApproval(updated) && !m.approved[id] {
		e.state = plugin.StatePendingApproval
		e.reason = "manifest added privileged permissions; approval required"
	} else if e.state != plugin.StateEnabled {
		e.state = plugin.StateRegistered
		e.reason = ""
	}
	e.manifest = updated
	e.failures = 0
	e.updated = m.now()
	m.mu.Unlock()
	m.record(plugin.AuditEvent{}, "reload", actor, id, "", true)
	return nil
}

// CheckHealth probes every enabled external plugin and disables it after
// cfg.FailureThreshold consecutive failures.
func (m *Manager) CheckHealth(ctx context.Context) {
	type probe struct {
		id     string
		path   string
		client *Client
	}

	m.mu.Lock()
	probes := make([]probe, 0, len(m.entries))
	for id, e := range m.entries {
		if e.state == plugin.StateEnabled && e.client != nil {
			probes = append(probes, probe{id: id, path: e.manifest.Healthcheck, client: e.client})
		}
	}
	m.mu.Unlock()

	for _, p := range probes {
		err := p.client.Health(ctx, p.path)

		m.mu.Lock()
		e, ok := m.entries[p.id]
		if !ok || e.state != plugin.StateEnabled {
			m.mu.Unlock()
			continue
		}
		if err != nil {
			e.failures++
			if e.failures >= m.cfg.FailureThreshold {
				e.state = plugin.StateFailed
				e.reason = "health check failed repeatedly"
				e.updated = m.now()
				reason := e.reason
				m.mu.Unlock()
				m.record(plugin.AuditEvent{}, "auto_disable", "health-monitor", p.id, reason, true)
				continue
			}
			e.reason = "health check failed"
			m.mu.Unlock()
			continue
		}
		e.failures = 0
		e.reason = ""
		m.mu.Unlock()
	}
}

// RunHealthChecks polls until ctx ends.
func (m *Manager) RunHealthChecks(ctx context.Context) {
	t := time.NewTicker(m.cfg.HealthInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.CheckHealth(ctx)
		}
	}
}

// List returns a snapshot sorted by ID.
func (m *Manager) List() []plugin.Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]plugin.Status, 0, len(m.entries))
	for _, e := range m.entries {
		out = append(out, plugin.Status{
			Manifest:  e.manifest,
			State:     e.state,
			Reason:    e.reason,
			Failures:  e.failures,
			UpdatedAt: e.updated,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Manifest.ID < out[j].Manifest.ID })
	return out
}

func (m *Manager) Get(id string) (plugin.Status, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[id]
	if !ok {
		return plugin.Status{}, false
	}
	return plugin.Status{
		Manifest:  e.manifest,
		State:     e.state,
		Reason:    e.reason,
		Failures:  e.failures,
		UpdatedAt: e.updated,
	}, true
}

// Shutdown stops every enabled built-in module.
func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	var mods []Module
	for _, e := range m.entries {
		if e.state == plugin.StateEnabled && e.module != nil {
			mods = append(mods, e.module)
		}
	}
	m.mu.Unlock()

	var firstErr error
	for _, mod := range mods {
		if err := mod.Stop(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
