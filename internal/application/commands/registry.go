package commands

import (
	"fmt"
	"sort"
	"strings"

	"github.com/akane-bot/akane/internal/domain/command"
)

// Registry maps names and aliases to commands.
type Registry struct {
	byName map[string]*entry
}

type entry struct {
	meta    command.Metadata
	handler Handler
}

func NewRegistry() *Registry {
	return &Registry{byName: make(map[string]*entry)}
}

// Register adds a command and its aliases. Duplicate names or aliases are a
// programming error and are reported instead of silently overwriting.
func (r *Registry) Register(meta command.Metadata, h Handler) error {
	name := strings.ToLower(strings.TrimSpace(meta.Name))
	if name == "" {
		return fmt.Errorf("command name is required")
	}
	if h == nil {
		return fmt.Errorf("command %q has no handler", name)
	}
	meta.Name = name
	meta.Aliases = normalizeAliases(meta.Aliases)

	for _, key := range append([]string{name}, meta.Aliases...) {
		if _, exists := r.byName[key]; exists {
			return fmt.Errorf("command name or alias %q already registered", key)
		}
	}

	e := &entry{meta: meta, handler: h}
	r.byName[name] = e
	for _, alias := range meta.Aliases {
		r.byName[alias] = e
	}
	return nil
}

func (r *Registry) Lookup(name string) (*entry, bool) {
	e, ok := r.byName[strings.ToLower(name)]
	return e, ok
}

// List returns registered metadata, deduplicated by name and sorted by
// category then name.
func (r *Registry) List() []command.Metadata {
	seen := make(map[string]bool, len(r.byName))
	out := make([]command.Metadata, 0, len(r.byName))
	for _, e := range r.byName {
		if seen[e.meta.Name] {
			continue
		}
		seen[e.meta.Name] = true
		out = append(out, e.meta)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Visible reports whether role may see and run meta.
func Visible(meta command.Metadata, role command.Role) bool {
	if meta.OwnerOnly && role != command.RoleOwner {
		return false
	}
	if meta.AdminOnly && role < command.RoleAdmin {
		return false
	}
	return true
}

func normalizeAliases(in []string) []string {
	out := make([]string, 0, len(in))
	for _, a := range in {
		a = strings.ToLower(strings.TrimSpace(a))
		if a != "" {
			out = append(out, a)
		}
	}
	return out
}
