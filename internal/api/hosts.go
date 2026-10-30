package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/kidyoh/tailbee/internal/fleet"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/query"
)

// HostsBody lists where containers come from: this server itself, and enrolled agents.
type HostsBody struct {
	Local  *LocalHost   `json:"local,omitempty" doc:"The Docker daemon this server reads directly (absent when Docker discovery is off)"`
	Agents []fleet.Host `json:"agents"`
}

// LocalHost is the hub's own Docker connection.
type LocalHost struct {
	Name      string `json:"name"`
	Connected bool   `json:"connected"`
	Readers   int    `json:"readers"`
	Error     string `json:"error,omitempty"`
}

// JoinCommands are ready-to-paste ways to add a host with a token.
type JoinCommands struct {
	Docker     string `json:"docker"`
	Binary     string `json:"binary"`
	Kubernetes string `json:"kubernetes"`
}

// JoinTokenCreated is returned once, with the token in clear.
type JoinTokenCreated struct {
	Token    string            `json:"token" doc:"Shown once; only a hash is kept"`
	Info     storage.JoinToken `json:"info"`
	Hub      string            `json:"hub" doc:"The address agents will dial"`
	Commands JoinCommands      `json:"commands"`
}

// JoinTokenInput creates a join token.
type JoinTokenInput struct {
	Body struct {
		Name      string `json:"name,omitempty" maxLength:"80"`
		Uses      int    `json:"uses,omitempty" doc:"How many hosts may join with it: 1 for one host, 0 or -1 for unlimited (a Kubernetes DaemonSet)"`
		ExpiresIn string `json:"expiresIn,omitempty" doc:"e.g. 24h or 7d; empty never expires"`
	}
}

type requestKey struct{}

// WithRequest makes the incoming request available to handlers (for absolute URLs).
func WithRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestKey{}, r)))
	})
}

func requestFrom(ctx context.Context) *http.Request {
	if r, ok := ctx.Value(requestKey{}).(*http.Request); ok {
		return r
	}
	return &http.Request{Host: "localhost:7070", Header: http.Header{}}
}

// hubURL is the address agents should use: the configured public URL, else what the
// browser used to reach us.
func (s *Server) hubURL(r *http.Request) string {
	if s.PublicURL != "" {
		return strings.TrimRight(s.PublicURL, "/")
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := r.Host
	if fh := r.Header.Get("X-Forwarded-Host"); fh != "" {
		host = fh
	}
	return scheme + "://" + host
}

// JoinCommandsFor builds the commands shown in "Add a host". fingerprint pins a
// self-signed hub certificate.
func JoinCommandsFor(hub, token, image, fingerprint string) JoinCommands {
	insecure, envInsecure := "", ""
	if strings.HasPrefix(hub, "http://") {
		insecure = " --insecure-http"
		envInsecure = " \\\n  -e TAILBEE_INSECURE_HTTP=true"
	} else if fingerprint != "" {
		insecure = " --fingerprint " + fingerprint
		envInsecure = " \\\n  -e TAILBEE_FINGERPRINT=" + fingerprint
	}
	return JoinCommands{
		Docker: fmt.Sprintf(`docker run -d --name tailbee-agent --restart unless-stopped \
  -v /var/run/docker.sock:/var/run/docker.sock:ro \
  -v tailbee-agent:/var/lib/tailbee-agent \
  -e TAILBEE_HUB=%s \
  -e TAILBEE_JOIN_TOKEN=%s%s \
  %s agent`, hub, token, envInsecure, image),
		Binary:     fmt.Sprintf("curl -fsSL https://tailbee.uk/install.sh | sh\nsudo tailbee agent install --hub %s --token %s%s", hub, token, insecure),
		Kubernetes: kubectlCommand(hub, token, fingerprint),
	}
}

func kubectlCommand(hub, token, fingerprint string) string {
	if strings.HasPrefix(hub, "http://") || fingerprint != "" {
		// kubectl won't fetch from an untrusted HTTPS (or plain HTTP) address without being
		// told; the manifest itself carries the pin or the opt-in for the agents.
		return fmt.Sprintf("curl -fsSk '%s/api/v1/agent/kubernetes.yaml?token=%s' | kubectl apply -f -", hub, token)
	}
	return fmt.Sprintf("kubectl apply -f '%s/api/v1/agent/kubernetes.yaml?token=%s'", hub, token)
}

func (s *Server) registerHosts(api huma.API) {
	need := func() error {
		if s.Fleet == nil {
			return huma.Error503ServiceUnavailable("multi-host is not available")
		}
		return nil
	}

	huma.Register(api, huma.Operation{OperationID: "listHosts", Method: http.MethodGet, Path: "/api/v1/hosts", Tags: []string{"hosts"},
		Summary: "Hosts sending logs: this server's own Docker daemon and enrolled agents"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body HostsBody }, error) {
			out := &struct{ Body HostsBody }{Body: HostsBody{Agents: []fleet.Host{}}}
			if s.DockerStatus != nil {
				st := s.DockerStatus()
				out.Body.Local = &LocalHost{Name: st.Host, Connected: st.Connected, Readers: st.Readers, Error: st.Error}
			}
			if s.Fleet != nil {
				hosts, err := s.Fleet.Hosts(ctx)
				if err != nil {
					return nil, err
				}
				out.Body.Agents = hosts
			}
			return out, nil
		})

	huma.Register(api, huma.Operation{OperationID: "removeHost", Method: http.MethodDelete, Path: "/api/v1/hosts/{id}", Tags: []string{"hosts"},
		Summary: "Revoke a host (its agent stops at once); with forget=true it is removed and may join again", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *struct {
			ID     int64 `path:"id"`
			Forget bool  `query:"forget"`
		}) (*struct{}, error) {
			if err := need(); err != nil {
				return nil, err
			}
			if err := s.Fleet.Revoke(ctx, in.ID, in.Forget); errors.Is(err, storage.ErrNotFound) {
				return nil, huma.Error404NotFound("host not found")
			} else if err != nil {
				return nil, err
			}
			return &struct{}{}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "listJoinTokens", Method: http.MethodGet, Path: "/api/v1/hosts/tokens", Tags: []string{"hosts"},
		Summary: "Join tokens (without their secret)"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []storage.JoinToken }, error) {
			if err := need(); err != nil {
				return nil, err
			}
			list, err := s.Fleet.JoinTokens(ctx)
			if err != nil {
				return nil, err
			}
			return &struct{ Body []storage.JoinToken }{Body: list}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "createJoinToken", Method: http.MethodPost, Path: "/api/v1/hosts/tokens", Tags: []string{"hosts"},
		Summary: "Create a join token and the commands that add a host with it", DefaultStatus: http.StatusCreated},
		func(ctx context.Context, in *JoinTokenInput) (*struct{ Body JoinTokenCreated }, error) {
			if err := need(); err != nil {
				return nil, err
			}
			var ttl time.Duration
			if in.Body.ExpiresIn != "" {
				d, err := query.ParseDuration(in.Body.ExpiresIn)
				if err != nil || d <= 0 {
					return nil, huma.Error422UnprocessableEntity("expiresIn: use a duration such as 24h or 7d")
				}
				ttl = d
			}
			tok, info, err := s.Fleet.CreateJoinToken(ctx, in.Body.Name, in.Body.Uses, ttl)
			if err != nil {
				return nil, err
			}
			hub := s.hubURL(requestFrom(ctx))
			return &struct{ Body JoinTokenCreated }{Body: JoinTokenCreated{Token: tok, Info: *info, Hub: hub, Commands: JoinCommandsFor(hub, tok, s.Image, s.TLSFingerprint)}}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "deleteJoinToken", Method: http.MethodDelete, Path: "/api/v1/hosts/tokens/{id}", Tags: []string{"hosts"},
		Summary: "Delete a join token (hosts that already joined keep working)", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *struct {
			ID int64 `path:"id"`
		}) (*struct{}, error) {
			if err := need(); err != nil {
				return nil, err
			}
			if err := s.Fleet.DeleteJoinToken(ctx, in.ID); errors.Is(err, storage.ErrNotFound) {
				return nil, huma.Error404NotFound("join token not found")
			} else if err != nil {
				return nil, err
			}
			return &struct{}{}, nil
		})
}
