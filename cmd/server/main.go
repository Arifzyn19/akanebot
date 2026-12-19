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
	"github.com/akane-bot/akane/internal/application/sessions"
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

	pool, err := postgres.Open(startupCtx, cfg.Database.URL, cfg.Database.MaxConns, connectTimeout)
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
	return runErr
}
