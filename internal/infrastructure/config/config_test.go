package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultsAreValid(t *testing.T) {
	cfg := Defaults()
	cfg.Database.URL = "postgres://u:p@localhost:5432/db"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("defaults should validate: %v", err)
	}
}

func TestLoadFileThenEnvOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	yml := "server:\n  port: 9000\ndatabase:\n  url: postgres://file:file@localhost:5432/file\n"
	if err := os.WriteFile(path, []byte(yml), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AKANE_SERVER_PORT", "9100")
	t.Setenv("AKANE_DATABASE_URL", "postgres://env:env@localhost:5432/env")

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Port != 9100 {
		t.Fatalf("port = %d, want env override 9100", cfg.Server.Port)
	}
	if !strings.Contains(cfg.Database.URL, "env:env") {
		t.Fatalf("database url = %q, want env override", cfg.Database.URL)
	}
}

func TestUnknownYAMLFieldRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("server:\n  prot: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for unknown field")
	}
}

func TestUnsafePublicBindRejected(t *testing.T) {
	cfg := Defaults()
	cfg.Database.URL = "postgres://u:p@localhost:5432/db"
	cfg.Server.Host = "0.0.0.0"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error binding to 0.0.0.0 without public: true")
	}

	cfg.Server.Host = ""
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error binding to all interfaces without public: true")
	}

	cfg.Server.Public = true
	if err := cfg.Validate(); err != nil {
		t.Fatalf("explicit public bind should validate: %v", err)
	}
}

func TestValidationErrors(t *testing.T) {
	base := func() Config {
		c := Defaults()
		c.Database.URL = "postgres://u:p@localhost:5432/db"
		return c
	}

	cases := map[string]func(*Config){
		"bad scheme":     func(c *Config) { c.Database.URL = "mysql://u:p@localhost/db" },
		"no db name":     func(c *Config) { c.Database.URL = "postgres://u:p@localhost:5432/" },
		"no host":        func(c *Config) { c.Database.URL = "postgres:///db" },
		"bad schema":     func(c *Config) { c.Database.Schema = "Bad-Schema" },
		"same schema":    func(c *Config) { c.WhatsApp.StoreSchema = c.Database.Schema },
		"bad log level":  func(c *Config) { c.Logging.Level = "trace" },
		"bad log format": func(c *Config) { c.Logging.Format = "xml" },
		"bad base path":  func(c *Config) { c.API.BasePath = "api/v1" },
		"zero pool":      func(c *Config) { c.Database.MaxConns = 0 },
		"zero timeout":   func(c *Config) { c.Database.ConnectTimeout = 0 },
		"zero shutdown":  func(c *Config) { c.Server.ShutdownTimeout = 0 },
		"bad port":       func(c *Config) { c.Server.Port = 70000 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := base()
			mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestCommandsEnvOverrides(t *testing.T) {
	t.Setenv("AKANE_DATABASE_URL", "postgres://u:p@127.0.0.1:5432/db?sslmode=disable")
	t.Setenv("AKANE_COMMANDS_PREFIX", "$")
	t.Setenv("AKANE_COMMANDS_ENABLED", "false")
	t.Setenv("AKANE_COMMANDS_OWNERS", "a@s, b@s,,")
	t.Setenv("AKANE_COMMANDS_ADMINS", "c@s")

	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Commands.Prefix != "$" || cfg.Commands.Enabled {
		t.Fatalf("commands = %+v", cfg.Commands)
	}
	if len(cfg.Commands.Owners) != 2 || cfg.Commands.Owners[1] != "b@s" {
		t.Fatalf("owners = %q", cfg.Commands.Owners)
	}
	if len(cfg.Commands.Admins) != 1 {
		t.Fatalf("admins = %q", cfg.Commands.Admins)
	}
}

func TestCommandsPrefixValidation(t *testing.T) {
	c := Defaults()
	c.Database.URL = "postgres://u:p@127.0.0.1:5432/db?sslmode=disable"
	c.Commands.Prefix = "!"
	if err := c.Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	c.Commands.Prefix = "a b"
	if err := c.Validate(); err == nil {
		t.Fatal("whitespace prefix accepted")
	}
	c.Commands.Prefix = "!!!!!"
	if err := c.Validate(); err == nil {
		t.Fatal("long prefix accepted")
	}
	c.Commands.Prefix = ""
	if err := c.Validate(); err == nil {
		t.Fatal("empty prefix accepted while enabled")
	}
	c.Commands.Enabled = false
	if err := c.Validate(); err != nil {
		t.Fatalf("disabled commands must not require a prefix: %v", err)
	}
}

func TestPluginsEnvOverrides(t *testing.T) {
	t.Setenv("AKANE_DATABASE_URL", "postgres://u:p@127.0.0.1:5432/db?sslmode=disable")
	t.Setenv("AKANE_PLUGINS_ENABLED", "false")
	t.Setenv("AKANE_PLUGINS_AUTO_START", "true")
	t.Setenv("AKANE_PLUGINS_APPROVED", "echo, weather")
	t.Setenv("AKANE_PLUGINS_EXTERNAL", "http://127.0.0.1:9100")
	t.Setenv("AKANE_PLUGINS_HEALTH_INTERVAL_SECONDS", "15")

	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Plugins.Enabled || !cfg.Plugins.AutoStart || cfg.Plugins.HealthInterval != 15 {
		t.Fatalf("plugins = %+v", cfg.Plugins)
	}
	if len(cfg.Plugins.Approved) != 2 || len(cfg.Plugins.External) != 1 {
		t.Fatalf("plugins = %+v", cfg.Plugins)
	}
}

func TestPluginsValidation(t *testing.T) {
	c := Defaults()
	c.Database.URL = "postgres://u:p@127.0.0.1:5432/db?sslmode=disable"
	if err := c.Validate(); err != nil {
		t.Fatalf("defaults rejected: %v", err)
	}
	c.Plugins.FailureThreshold = 0
	if err := c.Validate(); err == nil {
		t.Fatal("zero failure threshold accepted")
	}
	c.Plugins.FailureThreshold = 3
	c.Plugins.HealthInterval = 0
	if err := c.Validate(); err == nil {
		t.Fatal("zero health interval accepted")
	}
	c.Plugins.Enabled = false
	if err := c.Validate(); err != nil {
		t.Fatalf("disabled plugins must not require intervals: %v", err)
	}
}

func TestGroupsValidation(t *testing.T) {
	c := Defaults()
	c.Database.URL = "postgres://u:p@127.0.0.1:5432/db?sslmode=disable"
	c.Groups.Welcome = "welcome {user}"
	if err := c.Validate(); err != nil {
		t.Fatalf("valid template rejected: %v", err)
	}
	c.Groups.Goodbye = strings.Repeat("x", 513)
	if err := c.Validate(); err == nil {
		t.Fatal("oversized template accepted")
	}
}
