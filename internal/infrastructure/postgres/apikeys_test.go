package postgres

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/akane-bot/akane/internal/application/apikeys"
)

func testPool(t *testing.T) *APIKeyStore {
	t.Helper()
	dsn := testDSN(t)
	ctx := context.Background()
	exec(t, dsn, `DROP SCHEMA IF EXISTS akane CASCADE`)
	if _, err := Migrate(ctx, dsn, "akane"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	searchDSN, err := WithSearchPath(dsn, "akane")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := Open(ctx, searchDSN, 2, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return NewAPIKeyStore(pool)
}

func TestAPIKeyStoreLifecycle(t *testing.T) {
	store := testPool(t)
	ctx := context.Background()

	svc := apikeys.New(store)
	created, err := svc.Create(ctx, []apikeys.Scope{apikeys.ScopeSessionsRead, apikeys.ScopeEventsRead}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}

	key, hashLen, err := store.ByPrefix(ctx, created.Key.Prefix)
	if err != nil {
		t.Fatal(err)
	}
	if len(hashLen) != 32 || len(key.Scopes) != 2 || key.Scopes[1] != apikeys.ScopeEventsRead {
		t.Fatalf("key = %+v hash=%d", key, len(hashLen))
	}

	if _, err := svc.Authenticate(ctx, created.Secret); err != nil {
		t.Fatalf("authenticate: %v", err)
	}

	keys, err := svc.List(ctx)
	if err != nil || len(keys) != 1 {
		t.Fatalf("list = %v %v", keys, err)
	}
	if err := svc.Revoke(ctx, created.Key.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Revoke(ctx, created.Key.ID); err == nil {
		t.Fatal("double revoke succeeded")
	}
	if _, err := svc.Authenticate(ctx, created.Secret); err == nil {
		t.Fatal("revoked key authenticated")
	}
}

func TestSettingsStoreRoundTrip(t *testing.T) {
	testPool(t) // migrate
	dsn := testDSN(t)
	ctx := context.Background()
	searchDSN, err := WithSearchPath(dsn, "akane")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := Open(ctx, searchDSN, 2, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	store := NewSettingsStore(pool)
	if _, ok, err := store.Get(ctx, "welcome"); err != nil || ok {
		t.Fatalf("unset setting = ok=%t err=%v", ok, err)
	}
	if err := store.Put(ctx, "welcome", json.RawMessage(`{"enabled":true}`)); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(ctx, "welcome", json.RawMessage(`{"enabled":false}`)); err != nil {
		t.Fatal(err)
	}
	raw, ok, err := store.Get(ctx, "welcome")
	if err != nil || !ok || string(raw) != `{"enabled": false}` && string(raw) != `{"enabled":false}` {
		t.Fatalf("get = %s ok=%t err=%v", raw, ok, err)
	}
	all, err := store.All(ctx)
	if err != nil || len(all) != 1 {
		t.Fatalf("all = %v %v", all, err)
	}
}
