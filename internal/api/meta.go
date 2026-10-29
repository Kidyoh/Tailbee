package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/kidyoh/tailbee/internal/docker"
	"github.com/kidyoh/tailbee/internal/storage"
)

type InfoOutput struct {
	Body struct {
		Version   string          `json:"version"`
		Docker    *docker.Status  `json:"docker,omitempty" doc:"Absent when Docker discovery is disabled"`
		Demo      bool            `json:"demo"`
		Features  map[string]bool `json:"features"`
		Retention struct {
			MaxAgeHours float64 `json:"maxAgeHours"`
			MaxBytes    int64   `json:"maxBytes"`
		} `json:"retention"`
	}
}

type DemoOutput struct {
	Body struct {
		Running bool `json:"running"`
	}
}

type ContainersOutput struct {
	Body []Container
}

type SavedSearchesOutput struct {
	Body []storage.SavedSearch
}

type SavedSearchOutput struct {
	Body storage.SavedSearch
}

func (s *Server) registerMeta(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "getInfo", Method: http.MethodGet, Path: "/api/v1/info", Tags: []string{"system"},
		Summary: "Server version, data sources and enabled features",
	}, func(ctx context.Context, _ *struct{}) (*InfoOutput, error) {
		out := &InfoOutput{}
		out.Body.Version = s.Version
		if s.DockerStatus != nil {
			out.Body.Docker = s.DockerStatus()
		}
		out.Body.Demo = s.Demo != nil && s.Demo.Running()
		out.Body.Features = map[string]bool{"search": true, "live": true, "ai": false, "patterns": s.Templates != nil,
			"anomalies": s.Engine != nil, "alerts": s.Alerts != nil, "actions": false}
		out.Body.Retention.MaxAgeHours = s.Retention.MaxAge.Hours()
		out.Body.Retention.MaxBytes = s.Retention.MaxBytes
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "setDemo", Method: http.MethodPost, Path: "/api/v1/demo", Tags: []string{"system"},
		Summary: "Start or stop demo mode",
	}, func(ctx context.Context, in *struct {
		Body struct {
			Enabled bool `json:"enabled"`
		}
	}) (*DemoOutput, error) {
		if s.Demo == nil {
			return nil, huma.Error503ServiceUnavailable("demo mode unavailable")
		}
		if in.Body.Enabled {
			if err := s.Demo.Start(ctx); err != nil {
				return nil, err
			}
		} else {
			s.Demo.Stop()
		}
		out := &DemoOutput{}
		out.Body.Running = s.Demo.Running()
		return out, nil
	})
}

func (s *Server) registerContainers(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "listContainers", Method: http.MethodGet, Path: "/api/v1/containers", Tags: []string{"containers"},
		Summary: "All known containers, including removed ones that still have stored logs",
	}, func(ctx context.Context, _ *struct{}) (*ContainersOutput, error) {
		return &ContainersOutput{Body: s.containers()}, nil
	})
}

func (s *Server) registerSearches(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "listSavedSearches", Method: http.MethodGet, Path: "/api/v1/searches", Tags: []string{"searches"},
		Summary: "List saved searches",
	}, func(ctx context.Context, _ *struct{}) (*SavedSearchesOutput, error) {
		list, err := s.Store.SavedSearches(ctx)
		if err != nil {
			return nil, err
		}
		return &SavedSearchesOutput{Body: list}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "createSavedSearch", Method: http.MethodPost, Path: "/api/v1/searches", Tags: []string{"searches"},
		Summary: "Save a search", DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *struct {
		Body struct {
			Name  string `json:"name" minLength:"1" maxLength:"120"`
			Query string `json:"query" maxLength:"4000"`
		}
	}) (*SavedSearchOutput, error) {
		if _, err := s.parseQuery(in.Body.Query); err != nil {
			return nil, err
		}
		ss, err := s.Store.CreateSavedSearch(ctx, storage.SavedSearch{Name: strings.TrimSpace(in.Body.Name), Query: in.Body.Query})
		if err != nil {
			return nil, err
		}
		return &SavedSearchOutput{Body: ss}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "deleteSavedSearch", Method: http.MethodDelete, Path: "/api/v1/searches/{id}", Tags: []string{"searches"},
		Summary: "Delete a saved search", DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *struct {
		ID int64 `path:"id"`
	}) (*struct{}, error) {
		err := s.Store.DeleteSavedSearch(ctx, in.ID)
		if errors.Is(err, storage.ErrNotFound) {
			return nil, huma.Error404NotFound("saved search not found")
		}
		return nil, err
	})
}
