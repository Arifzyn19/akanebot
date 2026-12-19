package plugins

import (
	"errors"
	"strings"
	"testing"

	"github.com/akane-bot/akane/internal/domain/plugin"
)

func validManifest() plugin.Manifest {
	return plugin.Manifest{
		ID:          "echo",
		Name:        "Echo",
		Version:     "1.2.3",
		APIVersion:  plugin.APIVersion,
		Endpoint:    "http://127.0.0.1:9100",
		Permissions: []plugin.Permission{plugin.PermMessageSend},
	}
}

func TestValidateManifestAcceptsValid(t *testing.T) {
	if err := ValidateManifest(validManifest()); err != nil {
		t.Fatalf("valid manifest rejected: %v", err)
	}
	builtin := validManifest()
	builtin.Builtin = true
	builtin.Endpoint = ""
	if err := ValidateManifest(builtin); err != nil {
		t.Fatalf("builtin manifest rejected: %v", err)
	}
}

func TestValidateManifestRejects(t *testing.T) {
	cases := map[string]func(*plugin.Manifest){
		"path traversal id":  func(m *plugin.Manifest) { m.ID = "../etc" },
		"uppercase id":       func(m *plugin.Manifest) { m.ID = "Echo" },
		"empty name":         func(m *plugin.Manifest) { m.Name = "  " },
		"long description":   func(m *plugin.Manifest) { m.Description = strings.Repeat("x", 513) },
		"bad version":        func(m *plugin.Manifest) { m.Version = "v1" },
		"wrong api version":  func(m *plugin.Manifest) { m.APIVersion = "2" },
		"unknown permission": func(m *plugin.Manifest) { m.Permissions = []plugin.Permission{"shell.exec"} },
		"duplicate perm": func(m *plugin.Manifest) {
			m.Permissions = []plugin.Permission{plugin.PermGroupRead, plugin.PermGroupRead}
		},
		"unknown capability": func(m *plugin.Manifest) { m.Capabilities = []plugin.Permission{"root"} },
		"missing endpoint":   func(m *plugin.Manifest) { m.Endpoint = "" },
		"remote endpoint":    func(m *plugin.Manifest) { m.Endpoint = "http://example.com:9100" },
		"credentials":        func(m *plugin.Manifest) { m.Endpoint = "http://u:p@127.0.0.1:9100" },
		"query":              func(m *plugin.Manifest) { m.Endpoint = "http://127.0.0.1:9100/?x=1" },
		"bad scheme":         func(m *plugin.Manifest) { m.Endpoint = "file:///etc/passwd" },
		"health traversal":   func(m *plugin.Manifest) { m.Healthcheck = "/../../etc/passwd" },
		"huge config":        func(m *plugin.Manifest) { m.ConfigSchema = []byte(strings.Repeat("x", 33<<10)) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			m := validManifest()
			mutate(&m)
			if err := ValidateManifest(m); !errors.Is(err, ErrInvalidManifest) {
				t.Fatalf("err = %v, want ErrInvalidManifest", err)
			}
		})
	}
}
