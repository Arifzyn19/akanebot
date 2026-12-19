package apikeys

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// memStore is a hashed in-memory Store for tests and the default deployment.
type memStore struct {
	mu   sync.Mutex
	keys map[string]stored
}

type stored struct {
	key  Key
	hash []byte
}

func newMemStore() *memStore { return &memStore{keys: map[string]stored{}} }

func (m *memStore) Insert(_ context.Context, key Key, hash []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.keys[key.Prefix]; ok {
		return errors.New("duplicate prefix")
	}
	m.keys[key.Prefix] = stored{key: key, hash: append([]byte(nil), hash...)}
	return nil
}

func (m *memStore) ByPrefix(_ context.Context, prefix string) (Key, []byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.keys[prefix]
	if !ok {
		return Key{}, nil, errors.New("not found")
	}
	return s.key, append([]byte(nil), s.hash...), nil
}

func (m *memStore) Touch(_ context.Context, id string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for p, s := range m.keys {
		if s.key.ID == id {
			s.key.LastUsedAt = at
			m.keys[p] = s
		}
	}
	return nil
}

func (m *memStore) Revoke(_ context.Context, id string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for p, s := range m.keys {
		if s.key.ID == id {
			s.key.RevokedAt = at
			m.keys[p] = s
		}
	}
	return nil
}

func (m *memStore) List(context.Context) ([]Key, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Key, 0, len(m.keys))
	for _, s := range m.keys {
		out = append(out, s.key)
	}
	return out, nil
}

func fixedNow(ts time.Time) func() time.Time { return func() time.Time { return ts } }

func newTestService() (*Service, *memStore) {
	store := newMemStore()
	svc := New(store)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	svc.now = fixedNow(now)
	return svc, store
}

func TestCreateAndAuthenticate(t *testing.T) {
	svc, _ := newTestService()
	created, err := svc.Create(context.Background(), []Scope{ScopeSessionsRead, ScopeMessagesSend}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(created.Secret) != 43 {
		t.Fatalf("secret length = %d, want 43 (32 bytes base64url)", len(created.Secret))
	}
	if created.Key.Prefix != created.Secret[:PrefixLen] {
		t.Fatal("prefix mismatch")
	}

	key, err := svc.Authenticate(context.Background(), created.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if !key.HasScope(ScopeMessagesSend) || key.HasScope(ScopeSettingsWrite) {
		t.Fatalf("scopes = %v", key.Scopes)
	}
}

func TestAuthenticateRejects(t *testing.T) {
	svc, store := newTestService()
	created, err := svc.Create(context.Background(), []Scope{ScopeSessionsRead}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Authenticate(context.Background(), "short"); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("short key = %v", err)
	}
	if _, err := svc.Authenticate(context.Background(), created.Secret[:PrefixLen]+"tampered"); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("wrong secret = %v", err)
	}
	// Same prefix, different hash: constant-time compare must fail.
	if _, err := svc.Authenticate(context.Background(), "zzzzzzzz"+created.Secret[PrefixLen:]); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("unknown prefix = %v", err)
	}

	if err := svc.Revoke(context.Background(), created.Key.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(context.Background(), created.Secret); !errors.Is(err, ErrRevoked) {
		t.Fatalf("revoked = %v", err)
	}

	expired, err := svc.Create(context.Background(), []Scope{ScopeSessionsRead}, svc.now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	svc.now = fixedNow(svc.now().Add(2 * time.Hour))
	if _, err := svc.Authenticate(context.Background(), expired.Secret); !errors.Is(err, ErrExpired) {
		t.Fatalf("expired = %v", err)
	}
	if len(store.keys) != 2 {
		t.Fatalf("keys = %d", len(store.keys))
	}
}

func TestCreateValidates(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()

	if _, err := svc.Create(ctx, nil, time.Time{}); err == nil {
		t.Fatal("empty scopes accepted")
	}
	if _, err := svc.Create(ctx, []Scope{"root"}, time.Time{}); err == nil {
		t.Fatal("unknown scope accepted")
	}
	if _, err := svc.Create(ctx, []Scope{ScopeSessionsRead}, svc.now().Add(-time.Minute)); err == nil {
		t.Fatal("past expiry accepted")
	}
}

func TestBootstrapIdempotent(t *testing.T) {
	svc, _ := newTestService()
	secret, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	first, err := svc.Bootstrap(context.Background(), secret)
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Bootstrap(context.Background(), secret)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID {
		t.Fatalf("bootstrap not idempotent: %s vs %s", first.ID, second.ID)
	}
	key, err := svc.Authenticate(context.Background(), secret)
	if err != nil {
		t.Fatal(err)
	}
	if len(key.Scopes) != len(AllScopes) {
		t.Fatalf("bootstrap scopes = %v", key.Scopes)
	}
	if _, err := svc.Bootstrap(context.Background(), "short"); err == nil {
		t.Fatal("short bootstrap key accepted")
	}
}

func TestRotate(t *testing.T) {
	svc, store := newTestService()
	old, err := svc.Create(context.Background(), []Scope{ScopeSessionsRead, ScopeEventsRead}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	rotated, err := svc.Rotate(context.Background(), old.Key.ID, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if rotated.Secret == old.Secret {
		t.Fatal("rotation reused the secret")
	}
	if _, err := svc.Authenticate(context.Background(), old.Secret); !errors.Is(err, ErrRevoked) {
		t.Fatalf("old key = %v", err)
	}
	key, err := svc.Authenticate(context.Background(), rotated.Secret)
	if err != nil || !key.HasScope(ScopeEventsRead) {
		t.Fatalf("new key = %+v %v", key, err)
	}
	if _, err := svc.Rotate(context.Background(), old.Key.ID, time.Time{}); err == nil {
		t.Fatal("rotating a revoked key succeeded")
	}
	if len(store.keys) != 2 {
		t.Fatalf("stored = %d", len(store.keys))
	}
}

func TestHashIsStableAndSecret(t *testing.T) {
	h := Hash("abc")
	if len(h) != 32 {
		t.Fatalf("hash length = %d", len(h))
	}
	if string(h) == "abc" {
		t.Fatal("hash contains plaintext")
	}
	if string(Hash("abc")) != string(h) {
		t.Fatal("hash is not deterministic")
	}
}
