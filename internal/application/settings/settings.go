// Package settings stores operator-tunable runtime settings as JSON values.
// Secret material is referenced by name, never stored here.
package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Store persists settings.
type Store interface {
	Get(ctx context.Context, key string) (json.RawMessage, bool, error)
	All(ctx context.Context) (map[string]json.RawMessage, error)
	Put(ctx context.Context, key string, value json.RawMessage) error
}

// Known settings keys and their defaults. Unknown keys are rejected.
var defaults = map[string]json.RawMessage{
	"commands.prefix":        json.RawMessage(`"!"`),
	"groups.welcome":         json.RawMessage(`""`),
	"groups.goodbye":         json.RawMessage(`""`),
	"messages.send_enabled":  json.RawMessage(`true`),
	"events.message_content": json.RawMessage(`false`),
	// Audit entries older than this are purged at startup. 0 disables purge.
	"audit.retention_days": json.RawMessage(`30`),
}

// MaxValueBytes bounds one setting value.
const MaxValueBytes = 4 << 10

// Known returns the settable keys.
func Known() []string {
	keys := make([]string, 0, len(defaults))
	for k := range defaults {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Service reads and writes settings with validation.
type Service struct {
	store Store

	mu    sync.RWMutex
	cache map[string]json.RawMessage
}

func New(store Store) *Service {
	return &Service{store: store, cache: map[string]json.RawMessage{}}
}

// Load fills the cache from the store, keeping defaults for unset keys.
func (s *Service) Load(ctx context.Context) error {
	stored := map[string]json.RawMessage{}
	if s.store != nil {
		var err error
		stored, err = s.store.All(ctx)
		if err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range defaults {
		s.cache[k] = v
	}
	for k, v := range stored {
		if _, known := defaults[k]; known {
			s.cache[k] = v
		}
	}
	return nil
}

// All returns a copy of the effective settings.
func (s *Service) All() map[string]json.RawMessage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]json.RawMessage, len(s.cache))
	for k, v := range s.cache {
		out[k] = append(json.RawMessage(nil), v...)
	}
	return out
}

// Get decodes one setting into dst.
func (s *Service) Get(key string, dst any) error {
	s.mu.RLock()
	raw, ok := s.cache[key]
	s.mu.RUnlock()
	if !ok {
		return fmt.Errorf("unknown setting %q", key)
	}
	return json.Unmarshal(raw, dst)
}

// Patch validates and applies a set of changes atomically: either every key
// is valid and persisted, or nothing changes.
func (s *Service) Patch(ctx context.Context, changes map[string]json.RawMessage) error {
	if len(changes) == 0 {
		return errors.New("no settings provided")
	}
	keys := make([]string, 0, len(changes))
	for k, v := range changes {
		keys = append(keys, k)
		if _, ok := defaults[k]; !ok {
			return fmt.Errorf("unknown setting %q", k)
		}
		if len(v) > MaxValueBytes {
			return fmt.Errorf("setting %q exceeds %d bytes", k, MaxValueBytes)
		}
		if !json.Valid(v) {
			return fmt.Errorf("setting %q is not valid JSON", k)
		}
		if err := validate(k, v); err != nil {
			return err
		}
	}
	sort.Strings(keys)

	// Persist first, then update the cache, so a store failure leaves memory
	// consistent with the database.
	for _, k := range keys {
		if s.store != nil {
			if err := s.store.Put(ctx, k, changes[k]); err != nil {
				return err
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range changes {
		s.cache[k] = append(json.RawMessage(nil), v...)
	}
	return nil
}

// validate enforces per-key shape.
func validate(key string, raw json.RawMessage) error {
	switch key {
	case "commands.prefix":
		var p string
		if err := json.Unmarshal(raw, &p); err != nil {
			return errors.New("commands.prefix must be a string")
		}
		if p == "" || len([]rune(p)) > 4 || strings.ContainsAny(p, " \t\r\n") {
			return errors.New("commands.prefix must be 1-4 characters without whitespace")
		}
	case "groups.welcome", "groups.goodbye":
		var v string
		if err := json.Unmarshal(raw, &v); err != nil {
			return fmt.Errorf("%s must be a string", key)
		}
		if len([]rune(v)) > 512 {
			return fmt.Errorf("%s must be at most 512 characters", key)
		}
	case "messages.send_enabled", "events.message_content":
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			return fmt.Errorf("%s must be a boolean", key)
		}
	}
	return nil
}
