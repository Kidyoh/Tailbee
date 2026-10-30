package api

import (
	"context"
	"net/http"
	"sort"

	"github.com/danielgtaylor/huma/v2"

	"github.com/kidyoh/tailbee/internal/stats"
)

// ContainerUsage is one container's live resource usage.
type ContainerUsage struct {
	SourceID int64  `json:"sourceId"`
	Name     string `json:"name"`
	Project  string `json:"project,omitempty"`
	Service  string `json:"service,omitempty"`
	stats.View
}

// HostUsage sums a host's containers against its capacity.
type HostUsage struct {
	Name       string           `json:"name"`
	CPUs       int              `json:"cpus" doc:"0 when unknown"`
	Mem        uint64           `json:"mem" doc:"Host memory in bytes; 0 when unknown"`
	CPU        float64          `json:"cpu" doc:"Sum of the containers' CPU, in percent of one core"`
	MemUsed    uint64           `json:"memUsed"`
	Containers []ContainerUsage `json:"containers" doc:"Busiest CPU first"`
}

// UsageBody is the live resource usage of every host.
type UsageBody struct {
	Enabled bool        `json:"enabled" doc:"False when no source reports usage (Docker stats off, or no Docker)"`
	Hosts   []HostUsage `json:"hosts"`
}

func (s *Server) registerUsage(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "getUsage", Method: http.MethodGet, Path: "/api/v1/stats", Tags: []string{"containers"},
		Summary:     "Live CPU, memory, network and disk use of every container, by host",
		Description: "Samples every 5 seconds, with the last 5 minutes for sparklines. Kept in memory only."},
		func(ctx context.Context, _ *struct{}) (*struct{ Body UsageBody }, error) {
			out := &struct{ Body UsageBody }{Body: UsageBody{Hosts: []HostUsage{}}}
			if s.Usage == nil {
				return out, nil
			}
			caps := s.Usage.Capacities()
			hosts := map[string]*HostUsage{}
			for id, v := range s.Usage.Current() {
				c, ok := s.Registry.Get(id)
				if !ok {
					continue
				}
				h := hosts[c.Host]
				if h == nil {
					cp := caps[c.Host]
					h = &HostUsage{Name: c.Host, CPUs: cp.CPUs, Mem: cp.Mem, Containers: []ContainerUsage{}}
					hosts[c.Host] = h
				}
				h.CPU += v.CPU
				h.MemUsed += v.Mem
				h.Containers = append(h.Containers, ContainerUsage{SourceID: id, Name: c.Name, Project: c.Project, Service: c.Service, View: v})
			}
			for _, h := range hosts {
				sort.Slice(h.Containers, func(i, j int) bool {
					a, b := h.Containers[i], h.Containers[j]
					if a.CPU != b.CPU {
						return a.CPU > b.CPU
					}
					return a.Name < b.Name
				})
				out.Body.Hosts = append(out.Body.Hosts, *h)
			}
			sort.Slice(out.Body.Hosts, func(i, j int) bool { return out.Body.Hosts[i].Name < out.Body.Hosts[j].Name })
			out.Body.Enabled = len(out.Body.Hosts) > 0 || len(caps) > 0
			return out, nil
		})
}
