package postgres

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("AKANE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("AKANE_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	return dsn
}

func exec(t *testing.T, dsn, sql string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, sql); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func TestMigrateUpAndIdempotent(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	exec(t, dsn, `DROP SCHEMA IF EXISTS akane CASCADE`)

	v, err := Migrate(ctx, dsn, "akane")
	if err != nil {
		t.Fatalf("first migrate: %v", err)
	}
	if v < 1 {
		t.Fatalf("version = %d, want >= 1", v)
	}

	// Second run must be a no-op, not an error.
	again, err := Migrate(ctx, dsn, "akane")
	if err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	if again != v {
		t.Fatalf("version after second run = %d, want %d", again, v)
	}

	var settings, versionTable *string
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if err := conn.QueryRow(ctx,
		`SELECT to_regclass('akane.settings')::text, to_regclass('akane.schema_migrations')::text`,
	).Scan(&settings, &versionTable); err != nil {
		t.Fatal(err)
	}
	if settings == nil || *settings != "settings" {
		t.Fatalf("settings table missing: %v", settings)
	}
	if versionTable == nil {
		t.Fatal("schema_migrations table missing from akane schema")
	}
}

func TestMigrateDoesNotTouchWhatsmeowSchema(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	exec(t, dsn, `DROP SCHEMA IF EXISTS akane CASCADE`)
	exec(t, dsn, `CREATE SCHEMA IF NOT EXISTS whatsmeow; CREATE TABLE IF NOT EXISTS whatsmeow.marker (id int)`)
	t.Cleanup(func() { exec(t, dsn, `DROP SCHEMA IF EXISTS whatsmeow CASCADE`) })

	if _, err := Migrate(ctx, dsn, "akane"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	exec(t, dsn, `SELECT 1 FROM whatsmeow.marker`)
}

func TestMigrateRejectsBadSchema(t *testing.T) {
	dsn := testDSN(t)
	if _, err := Migrate(context.Background(), dsn, `akane"; DROP SCHEMA public; --`); err == nil {
		t.Fatal("expected invalid schema error")
	}
}

func TestOpenPingsAndRedactsPassword(t *testing.T) {
	dsn := testDSN(t)

	pool, err := Open(context.Background(), dsn, 2, 5*time.Second)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer pool.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}

	// Wrong credentials must fail without echoing the password.
	bad := strings.Replace(dsn, "akane:akane", "akane:supersecretpw", 1)
	_, err = Open(context.Background(), bad, 1, 3*time.Second)
	if err == nil {
		t.Fatal("expected connection error")
	}
	if strings.Contains(err.Error(), "supersecretpw") {
		t.Fatal("error leaks password")
	}
}
