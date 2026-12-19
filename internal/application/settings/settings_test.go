package settings

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
)

type memStore struct {
	mu   sync.Mutex
	data map[string]json.RawMessage
	err  error
}

func (m *memStore) Get(_ context.Context, key string) (json.RawMessage, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.data[key]
	return v, ok, nil
}

func (m *memStore) All(context.Context) (map[string]json.RawMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return nil, m.err
	}
	out := map[string]json.RawMessage{}
	for k, v := range m.data {
		out[k] = v
	}
	return out, nil
}

func (m *memStore) Put(_ context.Context, key string, value json.RawMessage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.data[key] = value
	return nil
}

func newService(t *testing.T) (*Service, *memStore) {
	t.Helper()
	store := &memStore{data: map[string]json.RawMessage{}}
	svc := New(store)
	if err := svc.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	return svc, store
}

func TestDefaultsLoaded(t *testing.T) {
	svc, _ := newService(t)
	var prefix string
	if err := svc.Get("commands.prefix", &prefix); err != nil || prefix != "!" {
		t.Fatalf("prefix = %q %v", prefix, err)
	}
	var content bool
	if err := svc.Get("events.message_content", &content); err != nil || content {
		t.Fatalf("message content default = %t %v", content, err)
	}
	if len(svc.All()) != len(Known()) {
		t.Fatalf("all = %d, known = %d", len(svc.All()), len(Known()))
	}
}

func TestPatchPersistsAndUpdates(t *testing.T) {
	svc, store := newService(t)
	if err := svc.Patch(context.Background(), map[string]json.RawMessage{
		"commands.prefix": json.RawMessage(`"$"`),
		"groups.welcome":  json.RawMessage(`"hi {user}"`),
	}); err != nil {
		t.Fatal(err)
	}
	var prefix string
	_ = svc.Get("commands.prefix", &prefix)
	if prefix != "$" {
		t.Fatalf("prefix = %q", prefix)
	}
	if len(store.data) != 2 {
		t.Fatalf("persisted = %d", len(store.data))
	}
}

func TestPatchRejects(t *testing.T) {
	svc, store := newService(t)
	cases := []map[string]json.RawMessage{
		{},
		{"nope": json.RawMessage(`1`)},
		{"commands.prefix": json.RawMessage(`""`)},
		{"commands.prefix": json.RawMessage(`"a b"`)},
		{"commands.prefix": json.RawMessage(`"!!!!!"`)},
		{"commands.prefix": json.RawMessage(`42`)},
		{"groups.welcome": json.RawMessage(`{"x":1}`)},
		{"messages.send_enabled": json.RawMessage(`"yes"`)},
		{"messages.send_enabled": json.RawMessage(`not json`)},
	}
	for _, changes := range cases {
		if err := svc.Patch(context.Background(), changes); err == nil {
			t.Fatalf("patch %v accepted", changes)
		}
	}
	if len(store.data) != 0 {
		t.Fatalf("rejected patch wrote data: %v", store.data)
	}
}

func TestPatchAtomicOnStoreFailure(t *testing.T) {
	svc, store := newService(t)
	store.err = errors.New("db down")
	if err := svc.Patch(context.Background(), map[string]json.RawMessage{
		"commands.prefix": json.RawMessage(`"$"`),
	}); err == nil {
		t.Fatal("store failure swallowed")
	}
	var prefix string
	_ = svc.Get("commands.prefix", &prefix)
	if prefix != "!" {
		t.Fatalf("cache changed despite failure: %q", prefix)
	}
}
