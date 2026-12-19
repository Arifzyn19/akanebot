package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/akane-bot/akane/internal/application/apikeys"
)

// APIKeyAdmin is the key-management capability. Secrets are only ever
// returned once, in the create/rotate response.
type APIKeyAdmin interface {
	List(ctx context.Context) ([]apikeys.Key, error)
	Create(ctx context.Context, scopes []apikeys.Scope, expiresAt time.Time) (apikeys.Created, error)
	Rotate(ctx context.Context, oldID string, expiresAt time.Time) (apikeys.Created, error)
	Revoke(ctx context.Context, id string) error
}

// APIKeyView is the safe shape: no hash, no secret.
type APIKeyView struct {
	ID         string   `json:"id"`
	Prefix     string   `json:"prefix"`
	Scopes     []string `json:"scopes"`
	CreatedAt  string   `json:"created_at"`
	ExpiresAt  string   `json:"expires_at,omitempty"`
	LastUsedAt string   `json:"last_used_at,omitempty"`
	RevokedAt  string   `json:"revoked_at,omitempty"`
}

func keyView(k apikeys.Key) APIKeyView {
	scopes := make([]string, 0, len(k.Scopes))
	for _, s := range k.Scopes {
		scopes = append(scopes, string(s))
	}
	view := APIKeyView{
		ID: k.ID, Prefix: k.Prefix, Scopes: scopes,
		CreatedAt: k.CreatedAt.UTC().Format(time.RFC3339),
	}
	if !k.ExpiresAt.IsZero() {
		view.ExpiresAt = k.ExpiresAt.UTC().Format(time.RFC3339)
	}
	if !k.LastUsedAt.IsZero() {
		view.LastUsedAt = k.LastUsedAt.UTC().Format(time.RFC3339)
	}
	if !k.RevokedAt.IsZero() {
		view.RevokedAt = k.RevokedAt.UTC().Format(time.RFC3339)
	}
	return view
}

// keyRequest carries the optional scope subset and expiry.
type keyRequest struct {
	Scopes    []string `json:"scopes"`
	ExpiresAt string   `json:"expires_at"`
}

// keyInput validates a keyRequest. Empty scopes mean "all known scopes".
func keyInput(req keyRequest, now time.Time) ([]apikeys.Scope, time.Time, error) {
	var scopes []apikeys.Scope
	if len(req.Scopes) == 0 {
		scopes = append(scopes, apikeys.AllScopes...)
	} else {
		for _, raw := range req.Scopes {
			scope := apikeys.Scope(raw)
			if !apikeys.ValidScope(scope) {
				return nil, time.Time{}, errors.New("unknown scope")
			}
			scopes = append(scopes, scope)
		}
	}
	var expires time.Time
	if req.ExpiresAt != "" {
		ts, err := time.Parse(time.RFC3339, req.ExpiresAt)
		if err != nil || !ts.After(now) {
			return nil, time.Time{}, errors.New("expires_at must be a future RFC3339 time")
		}
		expires = ts.UTC()
	}
	return scopes, expires, nil
}

func (s *Server) listAPIKeys(w http.ResponseWriter, r *http.Request, _ key) {
	if s.deps.APIKeyAdmin == nil {
		unavailable(w, r)
		return
	}
	keys, err := s.deps.APIKeyAdmin.List(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := make([]APIKeyView, 0, len(keys))
	for _, k := range keys {
		out = append(out, keyView(k))
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": out})
}

func (s *Server) createAPIKey(w http.ResponseWriter, r *http.Request, k key) {
	if s.deps.APIKeyAdmin == nil {
		unavailable(w, r)
		return
	}
	var req keyRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	scopes, expires, err := keyInput(req, time.Now())
	if err != nil {
		badRequest(w, r, err.Error())
		return
	}
	created, err := s.deps.APIKeyAdmin.Create(r.Context(), scopes, expires)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.audit(r, k, "api_key.create", created.Key.ID, "ok", "")
	// The plaintext secret is returned exactly once and never logged.
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"key": keyView(created.Key), "secret": created.Secret})
}

func (s *Server) rotateAPIKey(w http.ResponseWriter, r *http.Request, k key) {
	if s.deps.APIKeyAdmin == nil {
		unavailable(w, r)
		return
	}
	var req keyRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	_, expires, err := keyInput(req, time.Now())
	if err != nil {
		badRequest(w, r, err.Error())
		return
	}
	id := r.PathValue("keyID")
	created, err := s.deps.APIKeyAdmin.Rotate(r.Context(), id, expires)
	if err != nil {
		s.audit(r, k, "api_key.create", id, "error", "rotate")
		notFound(w, r, "API key")
		return
	}
	s.audit(r, k, "api_key.create", created.Key.ID, "ok", "rotated from "+id)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"key": keyView(created.Key), "secret": created.Secret})
}

func (s *Server) revokeAPIKey(w http.ResponseWriter, r *http.Request, k key) {
	if s.deps.APIKeyAdmin == nil {
		unavailable(w, r)
		return
	}
	id := r.PathValue("keyID")
	if id == k.ID {
		// Revoking the key that made the request is a foot-gun, not a feature.
		badRequest(w, r, "a key cannot revoke itself; use another key")
		return
	}
	if err := s.deps.APIKeyAdmin.Revoke(r.Context(), id); err != nil {
		s.audit(r, k, "api_key.revoke", id, "error", "")
		s.internalError(w, r, err)
		return
	}
	s.audit(r, k, "api_key.revoke", id, "ok", "")
	w.WriteHeader(http.StatusNoContent)
}
