package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/akane-bot/akane/internal/app"
	"github.com/akane-bot/akane/internal/application/events"
	"github.com/akane-bot/akane/internal/application/sessions"
	"github.com/akane-bot/akane/internal/domain/event"
	"github.com/akane-bot/akane/internal/infrastructure/config"
	"github.com/akane-bot/akane/internal/infrastructure/logging"
	"github.com/akane-bot/akane/internal/infrastructure/postgres"
	"github.com/akane-bot/akane/internal/version"
	"github.com/akane-bot/akane/internal/whatsapp"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "akane:", err)
		os.Exit(1)
	}
}

func run() error {
	configPath := flag.String("config", "", "path to config.yaml (default: ./config.yaml if present)")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println(version.String())
		return nil
	}

	path := *configPath
	if path == "" {
		if _, err := os.Stat("config.yaml"); err == nil {
			path = "config.yaml"
		}
	}

	cfg, err := config.Load(path)
	if err != nil {
		return err
	}

	log, err := logging.New(cfg.Logging.Level, cfg.Logging.Format)
	if err != nil {
		return err
	}
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	connectTimeout := time.Duration(cfg.Database.ConnectTimeout) * time.Second
	startupCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()

	// The application pool lives in the app schema; qualify via search_path so
	// queries never need schema prefixes.
	appDSN, err := postgres.WithSearchPath(cfg.Database.URL, cfg.Database.Schema)
	if err != nil {
		return err
	}
	pool, err := postgres.Open(startupCtx, appDSN, cfg.Database.MaxConns, connectTimeout)
	if err != nil {
		return err
	}
	defer pool.Close()
	log.Info("database connected", "max_conns", cfg.Database.MaxConns)

	migration, err := postgres.Migrate(startupCtx, cfg.Database.URL, cfg.Database.Schema)
	if err != nil {
		return err
	}
	log.Info("migrations applied", "schema", cfg.Database.Schema, "version", migration)

	waStore, err := whatsapp.OpenStore(startupCtx, cfg.Database.URL, cfg.WhatsApp.StoreSchema, log)
	if err != nil {
		return err
	}
	defer waStore.Close()

	manager, err := sessions.NewManager(ctx, waStore, log, sessions.DefaultOptions())
	if err != nil {
		return err
	}

	// Event engine: adapter events -> domain events -> bounded worker queue.
	deduper := events.NewDeduper(4096, 5*time.Minute)
	var recorder *postgres.MessageRecorder
	if cfg.Database.PersistMessageMetadata {
		recorder = postgres.NewMessageRecorder(pool)
	}
	dispatcher := events.New(events.Config{}, log, func(hctx context.Context, ev event.Event) error {
		if recorder != nil && ev.Kind == event.KindMessage && ev.Message != nil {
			if err := recorder.Record(hctx, postgres.MessageMetadata{
				SessionID:   ev.SessionID,
				MessageID:   ev.Message.ID,
				Direction:   "inbound",
				ChatJID:     ev.Message.Chat,
				SenderJID:   ev.Message.Sender,
				MessageType: string(ev.Message.Type),
				OccurredAt:  ev.OccurredAt,
			}); err != nil {
				return err
			}
		}
		log.Debug("event", "kind", ev.Kind, "session", ev.SessionID)
		return nil
	})
	dispatchCtx, stopDispatch := context.WithCancel(context.Background())
	defer stopDispatch()
	dispatcher.Start(dispatchCtx)

	manager.SetEventSink(func(re sessions.RoutedEvent) {
		ev, ok := events.FromWhatsApp(re.SessionID, re.Event)
		if !ok {
			return
		}
		if key := events.DedupeKey(ev); key != "" && deduper.Seen(key) {
			return
		}
		if err := dispatcher.TryPublish(ev); err != nil {
			log.Warn("event dropped", "kind", ev.Kind, "session", ev.SessionID, "error", err)
		}
	})

	server := app.New(
		cfg.Server.Host,
		cfg.Server.Port,
		time.Duration(cfg.Server.ShutdownTimeout)*time.Second,
		log,
		pool,
		version.String(),
	)

	log.Info("starting akane", "version", version.String(), "build", version.Commit)
	runErr := server.Run(ctx)

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), time.Duration(cfg.Server.ShutdownTimeout)*time.Second)
	defer cancelShutdown()
	if err := manager.Shutdown(shutdownCtx); err != nil && runErr == nil {
		return err
	}
	// Drain queued events; on timeout cancel workers.
	if err := dispatcher.Close(shutdownCtx); err != nil {
		stopDispatch()
		if runErr == nil {
			return err
		}
	}
	return runErr
}
