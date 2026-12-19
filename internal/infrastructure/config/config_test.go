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
