// Package apikeys issues, hashes and verifies bearer API keys. Plaintext keys
// are never stored: only SHA-256 of a 256-bit random key plus a lookup prefix.
package apikeys

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"
)

// PrefixLen is how much of the key is stored for lookup.
const PrefixLen = 8

// Errors are classified; handlers map them to HTTP responses without details.
var (
	ErrInvalidKey = errors.New("invalid API key")
	ErrExpired    = errors.New("API key expired")
	ErrRevoked    = errors.New("API key revoked")
	ErrNoStore    = errors.New("API key store unavailable")
)

// Scope is a permission granted to a key. The list is closed.
type Scope string

const (
	ScopeSessionsRead  Scope = "sessions:read"
	ScopeSessionsWrite Scope = "sessions:write"
	ScopeMessagesSend  Scope = "messages:send"
	ScopeGroupsRead    Scope = "groups:read"
	ScopePluginsRead   Scope = "plugins:read"
	ScopePluginsManage Scope = "plugins:manage"
	ScopeSettingsRead  Scope = "settings:read"
	ScopeSettingsWrite Scope = "settings:write"
	ScopeEventsRead    Scope = "events:read"
)

// AllScopes is the known scope set.
var AllScopes = []Scope{
	ScopeSessionsRead, ScopeSessionsWrite, ScopeMessagesSend, ScopeGroupsRead,
	ScopePluginsRead, ScopePluginsManage, ScopeSettingsRead, ScopeSettingsWrite, ScopeEventsRead,
}

func ValidScope(s Scope) bool {
	for _, known := range AllScopes {
		if s == known {
			return true
		}
	}
	return false
}

// Key is a stored key without its hash.
type Key struct {
	ID         string
	Prefix     string
	Scopes     []Scope
	CreatedAt  time.Time
	ExpiresAt  time.Time // zero = never
	LastUsedAt time.Time
	RevokedAt  time.Time // zero = active
}

// Active reports whether the key may authenticate now.
func (k Key) Active(now time.Time) bool {
	if !k.RevokedAt.IsZero() {
		return false
	}
	return k.ExpiresAt.IsZero() || now.Before(k.ExpiresAt)
}

// HasScope reports whether the key carries scope.
func (k Key) HasScope(scope Scope) bool {
	for _, s := range k.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}

// Store persists keys and their hashes.
type Store interface {
	Insert(ctx context.Context, key Key, hash []byte) error
	ByPrefix(ctx context.Context, prefix string) (Key, []byte, error)
	Touch(ctx context.Context, id string, at time.Time) error
	Revoke(ctx context.Context, id string, at time.Time) error
	List(ctx context.Context) ([]Key, error)
}

// Service manages keys and authenticates requests.
type Service struct {
	store Store
	now   func() time.Time
}

func New(store Store) *Service { return &Service{store: store, now: time.Now} }

// Created is the one-time result of key creation; Key is the plaintext.
type Created struct {
	Key    Key
	Secret string
}

// Generate returns a random 256-bit base64url key.
func Generate() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate API key: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// Hash is the stored representation of a key.
func Hash(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

// Create generates and stores a new key. expiresAt may be zero (never).
func (s *Service) Create(ctx context.Context, scopes []Scope, expiresAt time.Time) (Created, error) {
	if s.store == nil {
		return Created{}, ErrNoStore
	}
	for _, sc := range scopes {
		if !ValidScope(sc) {
			return Created{}, fmt.Errorf("unknown scope %q", sc)
		}
	}
	if len(scopes) == 0 {
		return Created{}, errors.New("at least one scope is required")
	}
	if !expiresAt.IsZero() && !expiresAt.After(s.now()) {
		return Created{}, errors.New("expiry must be in the future")
	}

	secret, err := Generate()
	if err != nil {
		return Created{}, err
	}
	key := Key{
		ID:        newID(),
		Prefix:    secret[:PrefixLen],
		Scopes:    append([]Scope(nil), scopes...),
		CreatedAt: s.now().UTC(),
		ExpiresAt: expiresAt.UTC(),
	}
	if err := s.store.Insert(ctx, key, Hash(secret)); err != nil {
		return Created{}, err
	}
	return Created{Key: key, Secret: secret}, nil
}

// Bootstrap ensures secret exists in the store, granting every scope. It is
// idempotent per prefix and used for the first operator key.
func (s *Service) Bootstrap(ctx context.Context, secret string) (Key, error) {
	if s.store == nil {
		return Key{}, ErrNoStore
	}
	if len(secret) <= PrefixLen {
		return Key{}, fmt.Errorf("%w: bootstrap key too short", ErrInvalidKey)
	}
	prefix := secret[:PrefixLen]
	if existing, _, err := s.store.ByPrefix(ctx, prefix); err == nil {
		return existing, nil
	}
	key := Key{
		ID:        newID(),
		Prefix:    prefix,
		Scopes:    append([]Scope(nil), AllScopes...),
		CreatedAt: s.now().UTC(),
	}
	if err := s.store.Insert(ctx, key, Hash(secret)); err != nil {
		return Key{}, err
	}
	return key, nil
}

// Authenticate verifies a bearer token. It returns a classified error and
// never reveals which check failed.
func (s *Service) Authenticate(ctx context.Context, secret string) (Key, error) {
	if s.store == nil {
		return Key{}, ErrNoStore
	}
	if len(secret) <= PrefixLen {
		return Key{}, ErrInvalidKey
	}
	key, stored, err := s.store.ByPrefix(ctx, secret[:PrefixLen])
	if err != nil {
		// Unknown prefix and store failure are indistinguishable to callers.
		return Key{}, ErrInvalidKey
	}
	if subtle.ConstantTimeCompare(Hash(secret), stored) != 1 {
		return Key{}, ErrInvalidKey
	}
	now := s.now()
	if !key.RevokedAt.IsZero() {
		return Key{}, ErrRevoked
	}
	if !key.ExpiresAt.IsZero() && !now.Before(key.ExpiresAt) {
		return Key{}, ErrExpired
	}
	// Throttle last-used writes to once a minute; failure is not fatal.
	if now.Sub(key.LastUsedAt) > time.Minute {
		_ = s.store.Touch(ctx, key.ID, now.UTC())
	}
	return key, nil
}

// Revoke disables a key immediately.
func (s *Service) Revoke(ctx context.Context, id string) error {
	if s.store == nil {
		return ErrNoStore
	}
	return s.store.Revoke(ctx, id, s.now().UTC())
}

// List returns stored keys without hashes.
func (s *Service) List(ctx context.Context) ([]Key, error) {
	if s.store == nil {
		return nil, ErrNoStore
	}
	return s.store.List(ctx)
}

// Rotate revokes oldID and issues a replacement with the same scopes.
func (s *Service) Rotate(ctx context.Context, oldID string, expiresAt time.Time) (Created, error) {
	keys, err := s.List(ctx)
	if err != nil {
		return Created{}, err
	}
	for _, k := range keys {
		if k.ID != oldID {
			continue
		}
		if !k.RevokedAt.IsZero() {
			return Created{}, ErrRevoked
		}
		if err := s.Revoke(ctx, oldID); err != nil {
			return Created{}, err
		}
		return s.Create(ctx, k.Scopes, expiresAt)
	}
	return Created{}, errors.New("API key not found")
}

func newID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		// crypto/rand failure is unrecoverable for key material.
		panic("apikeys: no randomness available")
	}
	return strings.ToLower(base64.RawURLEncoding.EncodeToString(buf))
}
