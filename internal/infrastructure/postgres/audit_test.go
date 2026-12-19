package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/akane-bot/akane/internal/application/audit"
)

func newAuditStore(t *testing.T) *AuditStore {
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
	pool, err := Open(ctx, searchDSN, 4, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return NewAuditStore(pool)
}

func TestAuditStoreRecordPurgeCount(t *testing.T) {
	store := newAuditStore(t)
	ctx := context.Background()
	now := time.Now().UTC()

	entries := []audit.Entry{
		{Actor: "api:k1", Action: audit.ActionMessageSend, Resource: "s1", Outcome: "ok", At: now.Add(-48 * time.Hour)},
		{Actor: "api:k1", Action: audit.ActionSessionDelete, Resource: "s2", Outcome: "ok", At: now.Add(-time.Hour)},
		{Actor: "command:owner@s", Action: audit.ActionJobCancel, Resource: "job1", Outcome: "error", At: now},
	}
	for _, e := range entries {
		if err := store.Record(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := store.Count(ctx); err != nil || n != 3 {
		t.Fatalf("count = %d %v", n, err)
	}

	// Retention removes only old entries.
	removed, err := store.PurgeBefore(ctx, now.Add(-24*time.Hour))
	if err != nil || removed != 1 {
		t.Fatalf("purge = %d %v", removed, err)
	}
	if n, _ := store.Count(ctx); n != 2 {
		t.Fatalf("count after purge = %d", n)
	}
}
