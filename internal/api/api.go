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

	"github.com/kidyoh/koozle/internal/docker"
	"github.com/kidyoh/koozle/internal/ingest"
	"github.com/kidyoh/koozle/internal/registry"
	"github.com/kidyoh/koozle/internal/storage"
)

// DemoController starts and stops demo mode.
type DemoController interface {
	Running() bool
	Start(ctx context.Context) error
	Stop()
}

// Deps are the services the API needs.
type Deps struct {
	Version      string
	Store        storage.Store
	Registry     *registry.Registry
	Hub          *ingest.Hub
	Meter        *ingest.Meter
	Demo         DemoController
	DockerStatus func() *docker.Status // nil when Docker is disabled
	Retention    storage.RetentionPolicy
	Log          *slog.Logger
	Now          func() time.Time
}

// APIVersion versions the HTTP contract (independent of the application version).
const APIVersion = "1.0.0"

// Server holds handler state.
type Server struct {
	Deps
	started time.Time
}

// New builds the API and registers every operation on mux.
func New(mux *http.ServeMux, deps Deps) huma.API {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Log == nil {
		deps.Log = slog.Default()
	}
	s := &Server{Deps: deps, started: deps.Now()}
	api := humago.New(mux, Config())
	s.register(api)
	return api
}

// Config is the huma configuration shared by the server and the spec generator.
func Config() huma.Config {
	cfg := huma.DefaultConfig("Koozle API", APIVersion)
	cfg.Info.Description = "Self-hosted container log intelligence. REST under /api/v1, Server-Sent Events under /api/v1/stream."
	cfg.OpenAPIPath = "/api/v1/openapi"
	cfg.DocsPath = "/api/v1/docs"
	cfg.SchemasPath = "/api/v1/schemas"
	cfg.CreateHooks = nil // no $schema links in response bodies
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
}
