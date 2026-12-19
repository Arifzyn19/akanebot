package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"

	"github.com/akane-bot/akane/internal/infrastructure/postgres"
)

// Store owns the whatsmeow SQL container. The schema is library-owned:
// app migrations must never touch it.
type Store struct {
	container *sqlstore.Container
	log       *slog.Logger
}

// OpenStore creates schema if needed and runs whatsmeow's own Upgrade.
// "pgx" is the registered database/sql driver; whatsmeow treats it as PostgreSQL.
func OpenStore(ctx context.Context, dsn, schema string, log *slog.Logger) (*Store, error) {
	if err := postgres.EnsureSchema(ctx, dsn, schema); err != nil {
		return nil, err
	}
	storeDSN, err := postgres.WithSearchPath(dsn, schema)
	if err != nil {
		return nil, err
	}

	container, err := sqlstore.New(ctx, "pgx", storeDSN, newWALogger(log))
	if err != nil {
		return nil, fmt.Errorf("open whatsmeow store: %w", err)
	}
	return &Store{container: container, log: log}, nil
}

func (s *Store) Close() error { return s.container.Close() }

// ListDevices lists paired device JIDs in the store.
func (s *Store) ListDevices(ctx context.Context) ([]string, error) {
	devices, err := s.container.GetAllDevices(ctx)
	if err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	jids := make([]string, 0, len(devices))
	for _, d := range devices {
		if d.ID != nil {
			jids = append(jids, d.ID.String())
		}
	}
	sort.Strings(jids)
	return jids, nil
}

// NewClient creates an unpaired device when jid is empty, otherwise loads that device.
// The returned client is not connected.
func (s *Store) NewClient(ctx context.Context, jid string) (Client, error) {
	var dev *store.Device
	if jid == "" {
		dev = s.container.NewDevice()
	} else {
		parsed, err := types.ParseJID(jid)
		if err != nil {
			return nil, fmt.Errorf("invalid JID: %w", err)
		}
		dev, err = s.container.GetDevice(ctx, parsed)
		if err != nil {
			return nil, fmt.Errorf("load device: %w", err)
		}
		if dev == nil {
			return nil, fmt.Errorf("load device %s: %w", jid, ErrDeviceNotFound)
		}
	}
	return newAdapter(whatsmeow.NewClient(dev, newWALogger(s.log)), s.log), nil
}

// ErrDeviceNotFound is returned when no device exists for a JID.
var ErrDeviceNotFound = errors.New("device not found")

// DeleteDevice removes a paired device and all of its session data from the store.
// The caller must have closed any client using the device first.
func (s *Store) DeleteDevice(ctx context.Context, jid string) error {
	parsed, err := types.ParseJID(jid)
	if err != nil {
		return fmt.Errorf("invalid JID: %w", err)
	}
	dev, err := s.container.GetDevice(ctx, parsed)
	if err != nil {
		return fmt.Errorf("load device: %w", err)
	}
	if dev == nil {
		// Already gone (e.g. WhatsApp logged the device out and whatsmeow
		// removed it): deletion is idempotent, the goal state holds.
		return nil
	}
	if err := s.container.DeleteDevice(ctx, dev); err != nil {
		return fmt.Errorf("delete device: %w", err)
	}
	return nil
}
