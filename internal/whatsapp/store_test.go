package whatsapp

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"go.mau.fi/whatsmeow/proto/waAdv"
	"go.mau.fi/whatsmeow/types"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("AKANE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("AKANE_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	return dsn
}

func dropSchema(t *testing.T, dsn, sql string) {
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

func TestStoreUpgradeAndDeviceRoundTrip(t *testing.T) {
	dsn := testDSN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	const schema = "akane_wa_test"
	dropSchema(t, dsn, `DROP SCHEMA IF EXISTS `+schema+` CASCADE`)
	t.Cleanup(func() { dropSchema(t, dsn, `DROP SCHEMA IF EXISTS `+schema+` CASCADE`) })

	store, err := OpenStore(ctx, dsn, schema, testLogger())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	jids, err := store.ListDevices(ctx)
	if err != nil {
		t.Fatalf("list devices: %v", err)
	}
	if len(jids) != 0 {
		t.Fatalf("fresh store has devices: %v", jids)
	}

	client, err := store.NewClient(ctx, "")
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	if client.JID() != "" {
		t.Fatalf("unpaired client reports JID %q", client.JID())
	}

	adapter, ok := client.(*Adapter)
	if !ok {
		t.Fatalf("unexpected client type %T", client)
	}
	wantJID := types.NewJID("15551234567", types.DefaultUserServer)
	adapter.cli.Store.ID = &wantJID
	adapter.cli.Store.Account = &waAdv.ADVSignedDeviceIdentity{
		Details:             []byte{1},
		AccountSignature:    make([]byte, 64),
		AccountSignatureKey: make([]byte, 32),
		DeviceSignature:     make([]byte, 64),
	}
	if err := adapter.cli.Store.Save(ctx); err != nil {
		t.Fatalf("save device: %v", err)
	}
	client.Close()

	jids, err = store.ListDevices(ctx)
	if err != nil {
		t.Fatalf("list after save: %v", err)
	}
	if len(jids) != 1 || jids[0] != wantJID.String() {
		t.Fatalf("JIDs = %v, want [%s]", jids, wantJID)
	}

	loaded, err := store.NewClient(ctx, wantJID.String())
	if err != nil {
		t.Fatalf("load client: %v", err)
	}
	if loaded.JID() != wantJID.String() {
		t.Fatalf("loaded JID = %q", loaded.JID())
	}
	if got := loaded.Status().State; got != StateDisconnected {
		t.Fatalf("loaded state = %q", got)
	}
	loaded.Close()

	if err := store.DeleteDevice(ctx, wantJID.String()); err != nil {
		t.Fatalf("delete device: %v", err)
	}
	jids, err = store.ListDevices(ctx)
	if err != nil {
		t.Fatalf("list after delete: %v", err)
	}
	if len(jids) != 0 {
		t.Fatalf("device survived delete: %v", jids)
	}
	// Deletion is idempotent: a device that WhatsApp already removed is the
	// goal state, not an error.
	if err := store.DeleteDevice(ctx, wantJID.String()); err != nil {
		t.Fatalf("second delete = %v, want nil", err)
	}
	if _, err := store.NewClient(ctx, wantJID.String()); !errors.Is(err, ErrDeviceNotFound) {
		t.Fatalf("load deleted device = %v, want ErrDeviceNotFound", err)
	}
}

func TestStoreRejectsBadSchema(t *testing.T) {
	dsn := testDSN(t)
	if _, err := OpenStore(context.Background(), dsn, `bad"; DROP SCHEMA public; --`, testLogger()); err == nil {
		t.Fatal("expected invalid schema error")
	}
}
