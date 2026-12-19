package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMessageRecorderIdempotent(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()
	exec(t, dsn, `DROP SCHEMA IF EXISTS akane CASCADE`)
	if _, err := Migrate(ctx, dsn, "akane"); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	searchDSN, err := WithSearchPath(dsn, "akane")
	if err != nil {
		t.Fatalf("search path: %v", err)
	}
	pool, err := Open(ctx, searchDSN, 2, 5*time.Second)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer pool.Close()

	rec := NewMessageRecorder(pool)
	md := MessageMetadata{
		SessionID:   "s1",
		MessageID:   "M1",
		Direction:   "inbound",
		ChatJID:     "1@s.whatsapp.net",
		SenderJID:   "2@s.whatsapp.net",
		MessageType: "text",
		OccurredAt:  time.Now().UTC(),
	}
	if err := rec.Record(ctx, md); err != nil {
		t.Fatalf("record: %v", err)
	}
	if err := rec.Record(ctx, md); err != nil {
		t.Fatalf("duplicate record must not error: %v", err)
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM message_metadata`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("rows = %d, want 1", count)
	}

	if err := rec.Record(ctx, MessageMetadata{Direction: "sideways"}); err == nil {
		t.Fatal("invalid direction accepted")
	}
}

func TestMessageMetadataHasNoBodyColumn(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()
	exec(t, dsn, `DROP SCHEMA IF EXISTS akane CASCADE`)
	if _, err := Migrate(ctx, dsn, "akane"); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var cols []string
	rows, err := pool.Query(ctx,
		`SELECT column_name FROM information_schema.columns
		  WHERE table_schema = 'akane' AND table_name = 'message_metadata'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			t.Fatal(err)
		}
		cols = append(cols, c)
	}
	for _, forbidden := range []string{"body", "text", "media", "payload", "content"} {
		for _, c := range cols {
			if c == forbidden {
				t.Fatalf("message_metadata must not store %q (columns: %v)", forbidden, cols)
			}
		}
	}
}
