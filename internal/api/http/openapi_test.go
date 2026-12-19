package httpapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/akane-bot/akane/internal/application/apikeys"
)

// documentedRoutes is the contract: every mounted /api/v1 route must appear in
// docs/openapi.yaml with the same method and path, and vice versa.
var documentedRoutes = []struct{ method, path string }{
	{http.MethodPost, "/api/v1/events/ticket"},
	{http.MethodGet, "/api/v1/sessions"},
	{http.MethodPost, "/api/v1/sessions"},
	{http.MethodGet, "/api/v1/sessions/{sessionID}"},
	{http.MethodPost, "/api/v1/sessions/{sessionID}/connect"},
	{http.MethodPost, "/api/v1/sessions/{sessionID}/disconnect"},
	{http.MethodDelete, "/api/v1/sessions/{sessionID}"},
	{http.MethodGet, "/api/v1/sessions/{sessionID}/pairing"},
	{http.MethodPost, "/api/v1/sessions/{sessionID}/messages"},
	{http.MethodGet, "/api/v1/sessions/{sessionID}/groups"},
	{http.MethodGet, "/api/v1/sessions/{sessionID}/groups/{groupJID}"},
	{http.MethodPost, "/api/v1/sessions/{sessionID}/groups/{groupJID}/actions"},
	{http.MethodGet, "/api/v1/plugins"},
	{http.MethodGet, "/api/v1/plugins/{pluginID}"},
	{http.MethodPost, "/api/v1/plugins/{pluginID}/enable"},
	{http.MethodPost, "/api/v1/plugins/{pluginID}/disable"},
	{http.MethodPost, "/api/v1/plugins/{pluginID}/reload"},
	{http.MethodGet, "/api/v1/commands"},
	{http.MethodGet, "/api/v1/settings"},
	{http.MethodPatch, "/api/v1/settings"},
	{http.MethodPost, "/api/v1/jobs"},
	{http.MethodGet, "/api/v1/jobs"},
	{http.MethodGet, "/api/v1/jobs/{jobID}"},
	{http.MethodPost, "/api/v1/jobs/{jobID}/cancel"},
	{http.MethodGet, "/api/v1/keys"},
	{http.MethodPost, "/api/v1/keys"},
	{http.MethodPost, "/api/v1/keys/{keyID}/rotate"},
	{http.MethodDelete, "/api/v1/keys/{keyID}"},
}

type openAPIDoc struct {
	OpenAPI string `yaml:"openapi"`
	Info    struct {
		Title   string `yaml:"title"`
		Version string `yaml:"version"`
	} `yaml:"info"`
	// Paths is intentionally generic: path items mix methods with shared
	// parameters, so each operation is inspected as a mapping.
	Paths      map[string]map[string]any `yaml:"paths"`
	Components struct {
		SecuritySchemes map[string]struct {
			Type   string `yaml:"type"`
			Scheme string `yaml:"scheme"`
		} `yaml:"securitySchemes"`
		Schemas map[string]struct {
			Type       string                    `yaml:"type"`
			Properties map[string]map[string]any `yaml:"properties"`
		} `yaml:"schemas"`
	} `yaml:"components"`
}

func loadOpenAPI(t *testing.T) openAPIDoc {
	t.Helper()
	raw, err := os.ReadFile("../../../docs/openapi.yaml")
	if err != nil {
		t.Fatalf("read OpenAPI document: %v", err)
	}
	var doc openAPIDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse OpenAPI document: %v", err)
	}
	return doc
}

func TestOpenAPIDocumentValid(t *testing.T) {
	doc := loadOpenAPI(t)

	if !strings.HasPrefix(doc.OpenAPI, "3.") {
		t.Fatalf("openapi = %q, want 3.x", doc.OpenAPI)
	}
	if doc.Info.Title == "" || doc.Info.Version == "" {
		t.Fatal("info.title and info.version are required")
	}
	if len(doc.Paths) == 0 {
		t.Fatal("no paths documented")
	}

	bearer, ok := doc.Components.SecuritySchemes["bearerAuth"]
	if !ok || bearer.Type != "http" || bearer.Scheme != "bearer" {
		t.Fatalf("bearerAuth = %+v", bearer)
	}

	// Every documented operation must reference only known security schemes and
	// known scopes.
	knownScopes := map[string]bool{}
	for _, scope := range apikeys.AllScopes {
		knownScopes[string(scope)] = true
	}
	for path, ops := range doc.Paths {
		for method, raw := range ops {
			op, ok := raw.(map[string]any)
			if !ok {
				continue // path-level parameters
			}
			requirements, _ := op["security"].([]any)
			for _, rawReq := range requirements {
				requirement, _ := rawReq.(map[string]any)
				for scheme, rawScopes := range requirement {
					if _, ok := doc.Components.SecuritySchemes[scheme]; !ok {
						t.Fatalf("%s %s uses unknown security scheme %q", method, path, scheme)
					}
					scopes, _ := rawScopes.([]any)
					for _, rawScope := range scopes {
						scope, _ := rawScope.(string)
						if !knownScopes[scope] {
							t.Fatalf("%s %s uses unknown scope %q", method, path, scope)
						}
					}
				}
			}
		}
	}

	// The error envelope is part of the contract.
	errSchema, ok := doc.Components.Schemas["Error"]
	if !ok || errSchema.Type != "object" {
		t.Fatal("Error schema missing")
	}
	if _, ok := errSchema.Properties["error"]; !ok {
		t.Fatal("Error schema lacks the error field")
	}
}

// TestRoutesMatchOpenAPI checks both directions: mounted routes are documented
// and documented /api/v1 operations are mounted.
func TestRoutesMatchOpenAPI(t *testing.T) {
	doc := loadOpenAPI(t)
	srv := newTestAPI(t, Deps{})

	documented := map[string]bool{}
	for path, ops := range doc.Paths {
		for method := range ops {
			switch method {
			case "get", "post", "patch", "put", "delete":
				documented[strings.ToUpper(method)+" "+path] = true
			}
		}
	}

	for _, rt := range documentedRoutes {
		req := httptest.NewRequest(rt.method, strings.ReplaceAll(strings.ReplaceAll(rt.path, "{sessionID}", "s1"), "{groupJID}", "1@g.us"), nil)
		_, pattern := srv.mux.Handler(req)
		if pattern == "" {
			t.Errorf("%s %s is not mounted", rt.method, rt.path)
			continue
		}
		if !documented[rt.method+" "+rt.path] {
			t.Errorf("%s %s is mounted but not documented", rt.method, rt.path)
		}
		delete(documented, rt.method+" "+rt.path)
	}

	// Remaining documented entries beside the WebSocket endpoint would be
	// stale. The WebSocket route is mounted separately (it upgrades).
	for key := range documented {
		if strings.HasPrefix(key, "GET /api/v1/events") || strings.HasPrefix(key, "GET /health") || key == "GET /version" || key == "GET /metrics" {
			continue
		}
		t.Errorf("%s is documented but not mounted", key)
	}
}
