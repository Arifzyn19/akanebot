package plugins

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/akane-bot/akane/internal/domain/plugin"
)

var (
	idRe      = regexp.MustCompile(`^[a-z][a-z0-9._-]{1,63}$`)
	versionRe = regexp.MustCompile(`^\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.-]+)?$`)
	pathRe    = regexp.MustCompile(`^/[A-Za-z0-9._~/-]*$`)
)

// Validation errors are sentinel-wrapped so callers can classify rejections.
var (
	ErrInvalidManifest = errors.New("invalid manifest")
)

func reject(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidManifest, fmt.Sprintf(format, args...))
}

// ValidateManifest enforces identity, versioning, API compatibility, endpoint
// safety and the closed permission allow-list.
func ValidateManifest(m plugin.Manifest) error {
	if !idRe.MatchString(m.ID) {
		return reject("id %q must match %s", m.ID, idRe)
	}
	if strings.TrimSpace(m.Name) == "" || len(m.Name) > 128 {
		return reject("name is required and must be at most 128 bytes")
	}
	if len(m.Description) > 512 {
		return reject("description exceeds 512 bytes")
	}
	if !versionRe.MatchString(m.Version) {
		return reject("version %q must be semver like 1.2.3", m.Version)
	}
	if m.APIVersion != plugin.APIVersion {
		return reject("api_version %q is not supported (host is %q)", m.APIVersion, plugin.APIVersion)
	}
	if len(m.ConfigSchema) > 32<<10 {
		return reject("config_schema exceeds 32 KiB")
	}

	if m.Healthcheck != "" {
		if !pathRe.MatchString(m.Healthcheck) || strings.Contains(m.Healthcheck, "..") {
			return reject("healthcheck %q must be a simple absolute path", m.Healthcheck)
		}
	}

	if !m.Builtin {
		if err := validateEndpoint(m.Endpoint); err != nil {
			return err
		}
	}

	seen := map[plugin.Permission]bool{}
	for _, p := range m.Permissions {
		if !plugin.KnownPermissions[p] {
			return reject("unknown permission %q", p)
		}
		if seen[p] {
			return reject("duplicate permission %q", p)
		}
		seen[p] = true
	}
	for _, p := range m.Capabilities {
		if !plugin.KnownPermissions[p] {
			return reject("unknown capability %q", p)
		}
	}
	return nil
}

// validateEndpoint requires a loopback http(s) URL without credentials, query
// or fragment. Plugins run beside the host, never across the network.
func validateEndpoint(endpoint string) error {
	if endpoint == "" {
		return reject("endpoint is required for external plugins")
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return reject("endpoint is not a valid URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return reject("endpoint scheme %q is not allowed", u.Scheme)
	}
	if u.User != nil {
		return reject("endpoint must not contain credentials")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return reject("endpoint must not contain a query or fragment")
	}
	switch u.Hostname() {
	case "127.0.0.1", "::1", "localhost":
	default:
		return reject("endpoint host %q is not loopback", u.Hostname())
	}
	return nil
}
