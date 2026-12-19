package main

import (
	"context"
	"time"

	httpapi "github.com/akane-bot/akane/internal/api/http"
	"github.com/akane-bot/akane/internal/application/apikeys"
	"github.com/akane-bot/akane/internal/application/audit"
)

// auditAdapter bridges the API's minimal Auditor to the audit service. The
// request context is not available in that interface, so records use a short
// bounded context of their own.
type auditAdapter struct{ logger *audit.Logger }

func (a auditAdapter) Log(action, actor, resource, outcome, detail string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	a.logger.Log(ctx, audit.Entry{
		Actor: actor, Action: audit.Action(action), Resource: resource,
		Outcome: outcome, Detail: detail,
	})
}

// apiKeyAdmin adapts the key service for the management endpoints.
type apiKeyAdmin struct{ svc *apikeys.Service }

func (a apiKeyAdmin) List(ctx context.Context) ([]apikeys.Key, error) {
	return a.svc.List(ctx)
}

func (a apiKeyAdmin) Create(ctx context.Context, scopes []apikeys.Scope, expiresAt time.Time) (apikeys.Created, error) {
	return a.svc.Create(ctx, scopes, expiresAt)
}

func (a apiKeyAdmin) Rotate(ctx context.Context, oldID string, expiresAt time.Time) (apikeys.Created, error) {
	return a.svc.Rotate(ctx, oldID, expiresAt)
}

func (a apiKeyAdmin) Revoke(ctx context.Context, id string) error { return a.svc.Revoke(ctx, id) }

var _ httpapi.APIKeyAdmin = apiKeyAdmin{}
var _ httpapi.Auditor = auditAdapter{}
