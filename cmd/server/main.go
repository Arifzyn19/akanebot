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

	httpapi "github.com/akane-bot/akane/internal/api/http"
	"github.com/akane-bot/akane/internal/app"
	"github.com/akane-bot/akane/internal/application/apikeys"
	"github.com/akane-bot/akane/internal/application/audit"
	"github.com/akane-bot/akane/internal/application/automation"
	"github.com/akane-bot/akane/internal/application/commands"
	"github.com/akane-bot/akane/internal/application/events"
	"github.com/akane-bot/akane/internal/application/eventshub"
	"github.com/akane-bot/akane/internal/application/groups"
	"github.com/akane-bot/akane/internal/application/messaging"
	"github.com/akane-bot/akane/internal/application/plugins"
	"github.com/akane-bot/akane/internal/application/sessions"
	"github.com/akane-bot/akane/internal/application/settings"
	"github.com/akane-bot/akane/internal/domain/plugin"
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
	return serve(ctx, cfg, log)
}

// serve runs the whole application with a loaded config until ctx ends. It is
// exported to tests (acceptance_test.go) so they boot the real wiring without
// flag parsing.
func serve(ctx context.Context, cfg config.Config, log *slog.Logger) error {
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

	// API authentication: hashed bearer keys. An operator-supplied bootstrap
	// key is inserted once (idempotent) with every scope.
	keySvc := apikeys.New(postgres.NewAPIKeyStore(pool))
	if cfg.API.BootstrapKey != "" {
		key, err := keySvc.Bootstrap(startupCtx, cfg.API.BootstrapKey)
		if err != nil {
			return fmt.Errorf("bootstrap API key: %w", err)
		}
		log.Info("bootstrap API key ready", "key_id", key.ID)
	}

	settingsSvc := settings.New(postgres.NewSettingsStore(pool))
	if err := settingsSvc.Load(startupCtx); err != nil {
		return err
	}

	// Audit trail: append-only, durable when the database is present.
	auditStore := postgres.NewAuditStore(pool)
	auditLog := audit.New(auditStore, log)

	// Retention: purge entries older than the configured window at startup.
	// Deletion is explicit and logged; the trail is never silently truncated.
	var auditRetentionDays int
	if err := settingsSvc.Get("audit.retention_days", &auditRetentionDays); err != nil {
		log.Warn("audit retention setting unreadable", "error", err)
	}
	if auditRetentionDays > 0 {
		cutoff := time.Now().UTC().AddDate(0, 0, -auditRetentionDays)
		if n, err := auditStore.PurgeBefore(startupCtx, cutoff); err != nil {
			log.Warn("audit retention purge failed", "error", err)
		} else if n > 0 {
			log.Info("audit retention purge", "removed", n, "cutoff", cutoff.Format(time.RFC3339))
		}
	}

	eventHub := eventshub.New(eventshub.Config{})
	defer eventHub.Close()

	// Plugin host: compile-in modules and loopback external plugins.
	var pluginMgr *plugins.Manager
	if cfg.Plugins.Enabled {
		pluginMgr = plugins.NewManager(plugins.Config{
			HealthInterval:   time.Duration(cfg.Plugins.HealthInterval) * time.Second,
			FailureThreshold: cfg.Plugins.FailureThreshold,
		}, cfg.Plugins.Approved, log)

		for _, endpoint := range cfg.Plugins.External {
			regCtx, cancelReg := context.WithTimeout(ctx, 5*time.Second)
			man, err := pluginMgr.RegisterExternal(regCtx, endpoint)
			cancelReg()
			if err != nil {
				log.Warn("external plugin rejected", "endpoint", endpoint, "error", err)
				continue
			}
			log.Info("external plugin registered", "plugin", man.ID, "version", man.Version)
		}

		if cfg.Plugins.AutoStart {
			for _, st := range pluginMgr.List() {
				if st.State != plugin.StateRegistered {
					continue
				}
				if err := pluginMgr.Enable(ctx, st.Manifest.ID, "startup"); err != nil {
					log.Warn("plugin enable failed", "plugin", st.Manifest.ID, "error", err)
				}
			}
		}
		// Plugin lifecycle changes go to the same durable audit trail.
		pluginMgr.SetAudit(func(ev plugin.AuditEvent) {
			outcome := "ok"
			if !ev.OK {
				outcome = "error"
			}
			auditLog.Log(context.Background(), audit.Entry{
				Actor: ev.Actor, Action: audit.Action("plugin." + ev.Action),
				Resource: ev.PluginID, Outcome: outcome, Detail: ev.Reason,
			})
		})
		go pluginMgr.RunHealthChecks(ctx)
	}

	// Outbound messaging: one service, sender resolved per session.
	msgSvc := messaging.NewMulti(sessionSender{mgr: manager}, messaging.DefaultConfig(), log)

	// Automation: durable jobs with a bounded worker pool. The scheduler is
	// started after event wiring so executors can use messaging.
	var (
		sched  *automation.Scheduler
		jobSvc *automation.Service
	)
	if cfg.Automation.Enabled {
		sched = automation.New(postgres.NewJobStore(pool), automation.Config{
			Workers:      cfg.Automation.Workers,
			PerSession:   cfg.Automation.PerSession,
			PollInterval: time.Duration(cfg.Automation.PollInterval) * time.Second,
			JobTimeout:   time.Duration(cfg.Automation.JobTimeout) * time.Second,
			SessionRate:  cfg.Automation.SessionRate,
			SessionBurst: cfg.Automation.SessionBurst,
		}, log)
		if err := automation.RegisterSendText(sched, automationSender{svc: msgSvc}); err != nil {
			return err
		}
		jobSvc = automation.NewService(sched)
	}

	// Command framework. Registered before events so the dispatcher handler
	// can reference it; the diagnostics closure reads the dispatcher lazily.
	var (
		dispatcher *events.Dispatcher
		cmdSvc     *commands.Service
		cmdReg     *commands.Registry
	)
	if cfg.Commands.Enabled {
		diag := runtimeDiagnostics{
			started: time.Now(),
			manager: manager,
			pool:    pool,
			stats: func() statusStats {
				st := dispatcher.Stats()
				return statusStats{Queued: st.Queued, Processed: st.Processed, Failed: st.Failed, Rejected: st.Rejected}
			},
		}
		reg := commands.NewRegistry()
		cmdReg = reg
		for _, register := range []struct {
			name string
			fn   func(*commands.Registry) error
		}{
			{"builtins", func(r *commands.Registry) error { return commands.RegisterBuiltins(r, diag) }},
			{"owner", commands.RegisterOwner},
			{"group", commands.RegisterGroup},
			{"utility", commands.RegisterUtility},
			{"automation", commands.RegisterAutomation},
		} {
			if err := register.fn(reg); err != nil {
				return fmt.Errorf("register %s commands: %w", register.name, err)
			}
		}
		var automationCap commands.AutomationService
		if jobSvc != nil {
			automationCap = automationCommands{svc: jobSvc, now: time.Now}
		}
		cmdSvc = commands.NewWithCapabilities(
			reg,
			commands.NewRoles(cfg.Commands.Owners, cfg.Commands.Admins),
			nil,
			commandReplier{svc: msgSvc},
			diag,
			sessionGroups{mgr: manager},
			automationCap,
			commands.Config{Prefix: cfg.Commands.Prefix},
			log,
		)
	}

	// Event engine: adapter events -> domain events -> bounded worker queue.
	deduper := events.NewDeduper(4096, 5*time.Minute)
	var recorder *postgres.MessageRecorder
	if cfg.Database.PersistMessageMetadata {
		recorder = postgres.NewMessageRecorder(pool)
	}
	var groupNotifier *groups.Notifier
	if cfg.Groups.Welcome != "" || cfg.Groups.Goodbye != "" {
		groupNotifier = groups.NewNotifier(groups.Config{Welcome: cfg.Groups.Welcome, Goodbye: cfg.Groups.Goodbye}, msgSvc, log)
	}
	var contentAllowed bool
	_ = settingsSvc.Get("events.message_content", &contentAllowed)
	sink := eventHandler{recorder: recorder, commands: cmdSvc, messaging: msgSvc, groups: groupNotifier, log: log, hub: eventHub, content: contentAllowed}
	dispatcher = events.New(events.Config{}, log, sink.Handle)
	dispatchCtx, stopDispatch := context.WithCancel(context.Background())
	defer stopDispatch()
	dispatcher.Start(dispatchCtx)
	if sched != nil {
		if err := sched.Start(ctx); err != nil {
			return err
		}
	}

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

	apiDeps := httpapi.Deps{
		Log:         log,
		DB:          pool,
		Version:     version.String(),
		APIKeys:     keySvc,
		Sessions:    apiSessions{mgr: manager},
		Messages:    apiMessages{svc: msgSvc},
		Groups:      apiGroups{groups: sessionGroups{mgr: manager}},
		Plugins:     apiPlugins{mgr: pluginMgr},
		Settings:    apiSettings{svc: settingsSvc},
		Events:      apiEvents{hub: eventHub},
		APIKeyAdmin: apiKeyAdmin{svc: keySvc},
		CORSOrigins: cfg.API.CORSOrigins,
		Audit:       auditAdapter{logger: auditLog},
		Metrics: serverMetrics{
			started:    time.Now(),
			sessions:   manager,
			dispatcher: func() events.Stats { return dispatcher.Stats() },
			jobs:       sched,
			plugins:    pluginMgr,
			hub:        eventHub,
		},
	}
	if cmdSvc != nil {
		apiDeps.Commands = apiCommands{svc: cmdSvc, reg: cmdReg}
	}
	if jobSvc != nil {
		apiDeps.Jobs = apiJobs{svc: jobSvc}
	}

	server := app.New(
		cfg.Server.Host,
		cfg.Server.Port,
		time.Duration(cfg.Server.ShutdownTimeout)*time.Second,
		log,
		apiDeps,
	)

	log.Info("starting akane", "version", version.String(), "build", version.Commit)
	runErr := server.Run(ctx)

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), time.Duration(cfg.Server.ShutdownTimeout)*time.Second)
	defer cancelShutdown()
	if err := manager.Shutdown(shutdownCtx); err != nil && runErr == nil {
		return err
	}
	if pluginMgr != nil {
		if err := pluginMgr.Shutdown(shutdownCtx); err != nil && runErr == nil {
			return err
		}
	}
	if sched != nil {
		if err := sched.Shutdown(shutdownCtx); err != nil && runErr == nil {
			return err
		}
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
