// Package config loads layered configuration: defaults, optional YAML file, then environment.
// Precedence (lowest to highest): defaults < YAML file < AKANE_* environment variables.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server     Server     `yaml:"server"`
	Database   Database   `yaml:"database"`
	WhatsApp   WhatsApp   `yaml:"whatsapp"`
	Logging    Logging    `yaml:"logging"`
	API        API        `yaml:"api"`
	Commands   Commands   `yaml:"commands"`
	Plugins    Plugins    `yaml:"plugins"`
	Groups     Groups     `yaml:"groups"`
	Automation Automation `yaml:"automation"`
}

// Automation configures the durable job scheduler. Timestamps are UTC; the
// scheduler has no local-timezone mode (see docs/API_SPEC.md and ADR 0009).
type Automation struct {
	Enabled      bool    `yaml:"enabled"`
	Workers      int     `yaml:"workers"`
	PerSession   int     `yaml:"per_session"`
	PollInterval int     `yaml:"poll_interval_seconds"`
	JobTimeout   int     `yaml:"job_timeout_seconds"`
	SessionRate  float64 `yaml:"session_rate_per_second"`
	SessionBurst int     `yaml:"session_burst"`
}

// Groups configures group membership notices. Empty templates disable them.
type Groups struct {
	Welcome string `yaml:"welcome"`
	Goodbye string `yaml:"goodbye"`
}

type Server struct {
	Host            string `yaml:"host"`
	Port            int    `yaml:"port"`
	Public          bool   `yaml:"public"`
	ShutdownTimeout int    `yaml:"shutdown_timeout_seconds"`
}

type Database struct {
	URL            string `yaml:"url"`
	Schema         string `yaml:"schema"`
	MaxConns       int32  `yaml:"max_conns"`
	ConnectTimeout int    `yaml:"connect_timeout_seconds"`
	// PersistMessageMetadata stores message metadata only (never bodies).
	PersistMessageMetadata bool `yaml:"persist_message_metadata"`
}

type WhatsApp struct {
	StoreSchema string `yaml:"store_schema"`
}

type Logging struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

type API struct {
	BasePath string `yaml:"base_path"`
	// CORSOrigins are extra exact browser origins allowed to call the API and
	// open the events WebSocket (e.g. the deployed dashboard). No wildcards.
	CORSOrigins []string `yaml:"cors_origins"`
	// BootstrapKey is an operator-supplied bearer key inserted once with all
	// scopes. It is a secret: set via AKANE_API_BOOTSTRAP_KEY, never a file.
	BootstrapKey string `yaml:"-"`
}

// Plugins configures the hybrid plugin host. External endpoints are loopback
// URLs serving the v1 plugin contract; approved IDs may hold permissions.
type Plugins struct {
	Enabled          bool     `yaml:"enabled"`
	AutoStart        bool     `yaml:"auto_start"`
	Approved         []string `yaml:"approved"`
	External         []string `yaml:"external"`
	HealthInterval   int      `yaml:"health_interval_seconds"`
	FailureThreshold int      `yaml:"failure_threshold"`
}

// Commands configures the chat command framework. Owner/admin JIDs gate
// privileged commands; nobody is privileged by default.
type Commands struct {
	Enabled bool     `yaml:"enabled"`
	Prefix  string   `yaml:"prefix"`
	Owners  []string `yaml:"owners"`
	Admins  []string `yaml:"admins"`
}

// Defaults are safe: loopback bind, no DSN.
func Defaults() Config {
	return Config{
		Server:   Server{Host: "127.0.0.1", Port: 8080, ShutdownTimeout: 15},
		Database: Database{Schema: "akane", MaxConns: 10, ConnectTimeout: 10},
		WhatsApp: WhatsApp{StoreSchema: "whatsmeow"},
		Logging:  Logging{Level: "info", Format: "json"},
		API:      API{BasePath: "/api/v1"},
		Commands: Commands{Enabled: true, Prefix: "!"},
		Plugins:  Plugins{Enabled: true, HealthInterval: 30, FailureThreshold: 3},
		Automation: Automation{
			Enabled: true, Workers: 4, PerSession: 1, PollInterval: 1,
			JobTimeout: 30, SessionRate: 2, SessionBurst: 4,
		},
	}
}

var schemaRe = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

// Load reads path (skipped when empty), applies env overrides, then validates.
func Load(path string) (Config, error) {
	cfg := Defaults()

	if path != "" {
		f, err := os.Open(path)
		if err != nil {
			return Config{}, fmt.Errorf("open config: %w", err)
		}
		defer f.Close()

		dec := yaml.NewDecoder(f)
		dec.KnownFields(true)
		if err := dec.Decode(&cfg); err != nil {
			return Config{}, fmt.Errorf("decode config: %w", err)
		}
	}

	if err := applyEnv(&cfg); err != nil {
		return Config{}, err
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func applyEnv(cfg *Config) error {
	str := []struct {
		key string
		dst *string
	}{
		{"AKANE_SERVER_HOST", &cfg.Server.Host},
		{"AKANE_DATABASE_URL", &cfg.Database.URL},
		{"AKANE_DATABASE_SCHEMA", &cfg.Database.Schema},
		{"AKANE_WHATSAPP_STORE_SCHEMA", &cfg.WhatsApp.StoreSchema},
		{"AKANE_LOGGING_LEVEL", &cfg.Logging.Level},
		{"AKANE_LOGGING_FORMAT", &cfg.Logging.Format},
		{"AKANE_API_BASE_PATH", &cfg.API.BasePath},
		{"AKANE_API_BOOTSTRAP_KEY", &cfg.API.BootstrapKey},
		{"AKANE_COMMANDS_PREFIX", &cfg.Commands.Prefix},
	}
	for _, e := range str {
		if v, ok := os.LookupEnv(e.key); ok {
			*e.dst = v
		}
	}

	ints := []struct {
		key string
		dst *int
	}{
		{"AKANE_SERVER_PORT", &cfg.Server.Port},
		{"AKANE_SERVER_SHUTDOWN_TIMEOUT_SECONDS", &cfg.Server.ShutdownTimeout},
		{"AKANE_DATABASE_CONNECT_TIMEOUT_SECONDS", &cfg.Database.ConnectTimeout},
	}
	for _, e := range ints {
		if v, ok := os.LookupEnv(e.key); ok {
			n, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("%s: %w", e.key, err)
			}
			*e.dst = n
		}
	}

	if v, ok := os.LookupEnv("AKANE_DATABASE_MAX_CONNS"); ok {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil {
			return fmt.Errorf("AKANE_DATABASE_MAX_CONNS: %w", err)
		}
		cfg.Database.MaxConns = int32(n)
	}
	if v, ok := os.LookupEnv("AKANE_DATABASE_PERSIST_MESSAGE_METADATA"); ok {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("AKANE_DATABASE_PERSIST_MESSAGE_METADATA: %w", err)
		}
		cfg.Database.PersistMessageMetadata = b
	}
	if v, ok := os.LookupEnv("AKANE_COMMANDS_ENABLED"); ok {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("AKANE_COMMANDS_ENABLED: %w", err)
		}
		cfg.Commands.Enabled = b
	}
	if v, ok := os.LookupEnv("AKANE_AUTOMATION_ENABLED"); ok {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("AKANE_AUTOMATION_ENABLED: %w", err)
		}
		cfg.Automation.Enabled = b
	}
	if v, ok := os.LookupEnv("AKANE_AUTOMATION_WORKERS"); ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("AKANE_AUTOMATION_WORKERS: %w", err)
		}
		cfg.Automation.Workers = n
	}
	if v, ok := os.LookupEnv("AKANE_PLUGINS_ENABLED"); ok {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("AKANE_PLUGINS_ENABLED: %w", err)
		}
		cfg.Plugins.Enabled = b
	}
	if v, ok := os.LookupEnv("AKANE_PLUGINS_AUTO_START"); ok {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("AKANE_PLUGINS_AUTO_START: %w", err)
		}
		cfg.Plugins.AutoStart = b
	}
	if v, ok := os.LookupEnv("AKANE_PLUGINS_APPROVED"); ok {
		cfg.Plugins.Approved = splitList(v)
	}
	if v, ok := os.LookupEnv("AKANE_PLUGINS_EXTERNAL"); ok {
		cfg.Plugins.External = splitList(v)
	}
	if v, ok := os.LookupEnv("AKANE_PLUGINS_HEALTH_INTERVAL_SECONDS"); ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("AKANE_PLUGINS_HEALTH_INTERVAL_SECONDS: %w", err)
		}
		cfg.Plugins.HealthInterval = n
	}
	if v, ok := os.LookupEnv("AKANE_COMMANDS_OWNERS"); ok {
		cfg.Commands.Owners = splitList(v)
	}
	if v, ok := os.LookupEnv("AKANE_COMMANDS_ADMINS"); ok {
		cfg.Commands.Admins = splitList(v)
	}
	if v, ok := os.LookupEnv("AKANE_API_CORS_ORIGINS"); ok {
		cfg.API.CORSOrigins = splitList(v)
	}
	if v, ok := os.LookupEnv("AKANE_SERVER_PUBLIC"); ok {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("AKANE_SERVER_PUBLIC: %w", err)
		}
		cfg.Server.Public = b
	}
	return nil
}

// splitList parses a comma-separated env value into trimmed entries.
func splitList(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (c Config) Validate() error {
	var errs []error

	if c.Server.Port < 0 || c.Server.Port > 65535 {
		errs = append(errs, fmt.Errorf("server.port must be 0-65535, got %d", c.Server.Port))
	}
	if !isLoopback(c.Server.Host) && !c.Server.Public {
		errs = append(errs, fmt.Errorf(
			"server.host %q is not loopback; set server.public: true to expose the API deliberately", c.Server.Host))
	}
	if c.Server.ShutdownTimeout <= 0 {
		errs = append(errs, errors.New("server.shutdown_timeout_seconds must be > 0"))
	}

	if c.Automation.Enabled {
		if c.Automation.Workers <= 0 || c.Automation.Workers > 64 {
			errs = append(errs, fmt.Errorf("automation.workers must be 1-64, got %d", c.Automation.Workers))
		}
		if c.Automation.PerSession <= 0 {
			errs = append(errs, errors.New("automation.per_session must be > 0"))
		}
		if c.Automation.PollInterval <= 0 {
			errs = append(errs, errors.New("automation.poll_interval_seconds must be > 0"))
		}
		if c.Automation.JobTimeout <= 0 {
			errs = append(errs, errors.New("automation.job_timeout_seconds must be > 0"))
		}
		if c.Automation.SessionRate <= 0 || c.Automation.SessionBurst <= 0 {
			errs = append(errs, errors.New("automation session rate and burst must be > 0"))
		}
	}

	if c.Database.URL == "" {
		errs = append(errs, errors.New("database.url is required"))
	} else if err := validateDSN(c.Database.URL); err != nil {
		errs = append(errs, err)
	}
	if c.Database.MaxConns <= 0 {
		errs = append(errs, errors.New("database.max_conns must be > 0"))
	}
	if c.Database.ConnectTimeout <= 0 {
		errs = append(errs, errors.New("database.connect_timeout_seconds must be > 0"))
	}
	for _, origin := range c.API.CORSOrigins {
		if origin == "*" || !strings.HasPrefix(origin, "http") {
			errs = append(errs, fmt.Errorf("api.cors_origins entry %q must be an exact http(s) origin", origin))
		}
	}
	if !schemaRe.MatchString(c.Database.Schema) {
		errs = append(errs, fmt.Errorf("database.schema %q must match %s", c.Database.Schema, schemaRe))
	}
	if !schemaRe.MatchString(c.WhatsApp.StoreSchema) {
		errs = append(errs, fmt.Errorf("whatsapp.store_schema %q must match %s", c.WhatsApp.StoreSchema, schemaRe))
	}
	if c.Database.Schema == c.WhatsApp.StoreSchema {
		errs = append(errs, errors.New("database.schema and whatsapp.store_schema must differ"))
	}

	if c.API.BootstrapKey != "" && len(c.API.BootstrapKey) < 32 {
		errs = append(errs, errors.New("api bootstrap key must be at least 32 characters"))
	}

	if c.Plugins.Enabled {
		if c.Plugins.HealthInterval <= 0 {
			errs = append(errs, errors.New("plugins.health_interval_seconds must be > 0"))
		}
		if c.Plugins.FailureThreshold <= 0 {
			errs = append(errs, errors.New("plugins.failure_threshold must be > 0"))
		}
	}

	if c.Commands.Enabled {
		if c.Commands.Prefix == "" {
			errs = append(errs, errors.New("commands.prefix is required when commands are enabled"))
		} else if strings.ContainsAny(c.Commands.Prefix, " \t\r\n") {
			errs = append(errs, errors.New("commands.prefix must not contain whitespace"))
		}
	}
	if len([]rune(c.Groups.Welcome)) > 512 || len([]rune(c.Groups.Goodbye)) > 512 {
		errs = append(errs, errors.New("groups.welcome and groups.goodbye must be at most 512 characters"))
	}

	if len(c.Commands.Prefix) > 4 {
		errs = append(errs, errors.New("commands.prefix must be at most 4 characters"))
	}

	switch c.Logging.Level {
	case "debug", "info", "warn", "error":
	default:
		errs = append(errs, fmt.Errorf("logging.level %q must be debug|info|warn|error", c.Logging.Level))
	}
	switch c.Logging.Format {
	case "json", "text":
	default:
		errs = append(errs, fmt.Errorf("logging.format %q must be json|text", c.Logging.Format))
	}

	if !strings.HasPrefix(c.API.BasePath, "/") {
		errs = append(errs, fmt.Errorf("api.base_path %q must start with /", c.API.BasePath))
	}

	return errors.Join(errs...)
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func validateDSN(dsn string) error {
	u, err := url.Parse(dsn)
	if err != nil {
		return fmt.Errorf("database.url: %w", err)
	}
	if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return fmt.Errorf("database.url must use postgres/postgresql scheme, got %q", u.Scheme)
	}
	if u.Host == "" {
		return errors.New("database.url missing host")
	}
	if strings.Trim(u.Path, "/") == "" {
		return errors.New("database.url missing database name")
	}
	return nil
}
