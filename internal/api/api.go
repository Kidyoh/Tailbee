// Package api exposes the REST (/api/v1) and SSE (/api/v1/stream) endpoints. Handlers are
// declared with huma so the OpenAPI document is generated from the code.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/kidyoh/tailbee/internal/alerts"
	"github.com/kidyoh/tailbee/internal/anomaly"
	"github.com/kidyoh/tailbee/internal/auth"
	"github.com/kidyoh/tailbee/internal/docker"
	"github.com/kidyoh/tailbee/internal/fleet"
	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/registry"
	"github.com/kidyoh/tailbee/internal/sandbox"
	"github.com/kidyoh/tailbee/internal/stats"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/templates"
)

// DemoController starts and stops demo mode.
type DemoController interface {
	Running() bool
	Start(ctx context.Context) error
	Stop()
}

// Deps are the services the API needs.
type Deps struct {
	Version        string
	Store          storage.Store
	Registry       *registry.Registry
	Hub            *ingest.Hub
	Meter          *ingest.Meter
	Demo           DemoController
	DockerStatus   func() *docker.Status // nil when Docker is disabled
	Retention      storage.RetentionPolicy
	Intel          IntelStore         // templates, events, anomalies, alerting data
	Templates      *templates.Service // nil disables pattern endpoints
	Engine         *anomaly.Engine    // nil disables anomaly endpoints
	Alerts         *alerts.Manager    // nil disables alert delivery
	Auth           *auth.Service      // nil: no authentication endpoints (tests, spec)
	Sandbox        *sandbox.Sandbox   // non-nil when running as the public demo
	Fleet          *fleet.Hub         // agents on other hosts; nil disables multi-host
	PublicURL      string             // configured public address (for join commands)
	Image          string             // container image for join commands
	TLSFingerprint string             // self-signed hub certificate pin, added to join commands
	TLSPin         string             // the same certificate's public-key pin, for curl
	Usage          *stats.Store       // live resource usage; nil hides it
	Log            *slog.Logger
	Now            func() time.Time
}

// APIVersion versions the HTTP contract (independent of the application version).
const APIVersion = "1.0.0"

// Server holds handler state.
type Server struct {
	Deps
	started time.Time
	notify  *notifier
}

// New builds the API and registers every operation on mux.
func New(mux *http.ServeMux, deps Deps) huma.API {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Log == nil {
		deps.Log = slog.Default()
	}
	s := &Server{Deps: deps, started: deps.Now(), notify: newNotifier()}
	if deps.Engine != nil {
		deps.Engine.Subscribe(s.notify.publish)
	}
	api := humago.New(mux, Config())
	s.register(api)
	return api
}

// Config is the huma configuration shared by the server and the spec generator.
func Config() huma.Config {
	cfg := huma.DefaultConfig("Tailbee API", APIVersion)
	cfg.Info.Description = "Self-hosted container log intelligence. REST under /api/v1, Server-Sent Events under /api/v1/stream."
	cfg.OpenAPIPath = "/api/v1/openapi"
	cfg.DocsPath = "/api/v1/docs"
	cfg.SchemasPath = "/api/v1/schemas"
	cfg.CreateHooks = nil // no $schema links in response bodies
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"session": {Type: "apiKey", In: "cookie", Name: auth.CookieName, Description: "Browser session from POST /api/v1/auth/login"},
		"token":   {Type: "http", Scheme: "bearer", Description: "API token (tbee_…) created under Settings → API tokens"},
	}
	cfg.Security = []map[string][]string{{"session": {}}, {"token": {}}}
	return cfg
}

// Spec returns the OpenAPI document without starting a server.
func Spec() *huma.OpenAPI {
	mux := http.NewServeMux()
	api := New(mux, Deps{})
	return api.OpenAPI()
}

func (s *Server) register(api huma.API) {
	s.registerMeta(api)
	s.registerContainers(api)
	s.registerLogs(api)
	s.registerSearches(api)
	s.registerOverview(api)
	s.registerStreams(api)
	s.registerPatterns(api)
	s.registerAnomalies(api)
	s.registerAlerts(api)
	s.registerAuth(api)
	s.registerHosts(api)
	s.registerUsage(api)
}
