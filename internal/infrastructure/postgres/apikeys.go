package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/akane-bot/akane/internal/application/apikeys"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// APIKeyStore persists hashed API keys. Plaintext keys never reach it.
type APIKeyStore struct {
	pool *pgxpool.Pool
}

func NewAPIKeyStore(pool *pgxpool.Pool) *APIKeyStore { return &APIKeyStore{pool: pool} }

func (s *APIKeyStore) Insert(ctx context.Context, key apikeys.Key, hash []byte) error {
	scopes := make([]string, len(key.Scopes))
	for i, sc := range key.Scopes {
		scopes[i] = string(sc)
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO api_keys (id, key_prefix, key_hash, scopes, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		key.ID, key.Prefix, hash, scopes, key.CreatedAt, nullableTime(key.ExpiresAt))
	if err != nil {
		return fmt.Errorf("insert API key: %w", err)
	}
	return nil
}

func (s *APIKeyStore) ByPrefix(ctx context.Context, prefix string) (apikeys.Key, []byte, error) {
	var (
		key       apikeys.Key
		hash      []byte
		scopes    []string
		expiresAt *time.Time
		lastUsed  *time.Time
		revokedAt *time.Time
	)
	err := s.pool.QueryRow(ctx, `
		SELECT id, key_prefix, key_hash, scopes, created_at, expires_at, last_used_at, revoked_at
		FROM api_keys WHERE key_prefix = $1`, prefix).
		Scan(&key.ID, &key.Prefix, &hash, &scopes, &key.CreatedAt, &expiresAt, &lastUsed, &revokedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apikeys.Key{}, nil, errors.New("API key not found")
		}
		return apikeys.Key{}, nil, fmt.Errorf("load API key: %w", err)
	}

	key.Scopes = make([]apikeys.Scope, len(scopes))
	for i, sc := range scopes {
		key.Scopes[i] = apikeys.Scope(sc)
	}
	if expiresAt != nil {
		key.ExpiresAt = *expiresAt
	}
	if lastUsed != nil {
		key.LastUsedAt = *lastUsed
	}
	if revokedAt != nil {
		key.RevokedAt = *revokedAt
	}
	return key, hash, nil
}

func (s *APIKeyStore) Touch(ctx context.Context, id string, at time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE api_keys SET last_used_at = $2 WHERE id = $1`, id, at)
	if err != nil {
		return fmt.Errorf("touch API key: %w", err)
	}
	return nil
}

func (s *APIKeyStore) Revoke(ctx context.Context, id string, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE api_keys SET revoked_at = $2 WHERE id = $1 AND revoked_at IS NULL`, id, at)
	if err != nil {
		return fmt.Errorf("revoke API key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errors.New("API key not found or already revoked")
	}
	return nil
}

func (s *APIKeyStore) List(ctx context.Context) ([]apikeys.Key, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, key_prefix, scopes, created_at, expires_at, last_used_at, revoked_at
		FROM api_keys ORDER BY created_at`)
	if err != nil {
		return nil, fmt.Errorf("list API keys: %w", err)
	}
	defer rows.Close()

	var out []apikeys.Key
	for rows.Next() {
		var (
			key       apikeys.Key
			scopes    []string
			expiresAt *time.Time
			lastUsed  *time.Time
			revokedAt *time.Time
		)
		if err := rows.Scan(&key.ID, &key.Prefix, &scopes, &key.CreatedAt, &expiresAt, &lastUsed, &revokedAt); err != nil {
			return nil, fmt.Errorf("scan API key: %w", err)
		}
		for _, sc := range scopes {
			key.Scopes = append(key.Scopes, apikeys.Scope(sc))
		}
		if expiresAt != nil {
			key.ExpiresAt = *expiresAt
		}
		if lastUsed != nil {
			key.LastUsedAt = *lastUsed
		}
		if revokedAt != nil {
			key.RevokedAt = *revokedAt
		}
		out = append(out, key)
	}
	return out, rows.Err()
}

// SettingsStore persists scoped runtime settings as JSON values.
type SettingsStore struct {
	pool *pgxpool.Pool
}

func NewSettingsStore(pool *pgxpool.Pool) *SettingsStore { return &SettingsStore{pool: pool} }

// Get returns one setting; ok is false when unset.
func (s *SettingsStore) Get(ctx context.Context, key string) (json.RawMessage, bool, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT value FROM settings WHERE key = $1`, key).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("get setting: %w", err)
	}
	return raw, true, nil
}

// All returns every setting ordered by key.
func (s *SettingsStore) All(ctx context.Context) (map[string]json.RawMessage, error) {
	rows, err := s.pool.Query(ctx, `SELECT key, value FROM settings ORDER BY key`)
	if err != nil {
		return nil, fmt.Errorf("list settings: %w", err)
	}
	defer rows.Close()

	out := map[string]json.RawMessage{}
	for rows.Next() {
		var (
			key string
			raw []byte
		)
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, fmt.Errorf("scan setting: %w", err)
		}
		out[key] = raw
	}
	return out, rows.Err()
}

// Put writes one setting atomically.
func (s *SettingsStore) Put(ctx context.Context, key string, value json.RawMessage) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO settings (key, value, updated_at) VALUES ($1, $2, now())
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, key, []byte(value))
	if err != nil {
		return fmt.Errorf("put setting: %w", err)
	}
	return nil
}

func nullableTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}
