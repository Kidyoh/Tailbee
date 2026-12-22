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
	OneLine    string `json:"oneLine" doc:"curl … | sudo sh: downloads the agent from the hub and installs it as a service"`
	Docker     string `json:"docker"`
	Binary     string `json:"binary"`
	Kubernetes string `json:"kubernetes"`
	SSH        string `json:"ssh" doc:"Run on the hub: installs agents on servers over SSH"`
	CloudInit  string `json:"cloudInit" doc:"cloud-init user-data for new virtual machines"`
	Ansible    string `json:"ansible" doc:"An Ansible playbook for an inventory of servers"`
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

// JoinURL is the one-line install's address for a token.
func JoinURL(hub, token string) string { return strings.TrimRight(hub, "/") + "/join/" + token }

// OneLineFetch is the curl that fetches the install script; with a pin (self-signed hub)
// curl checks the hub's public key instead of a certificate authority.
func OneLineFetch(hub, token, pin string) string {
	if pin != "" && strings.HasPrefix(hub, "https://") {
		return fmt.Sprintf("curl -fsSL --insecure --pinnedpubkey '%s' %s", pin, JoinURL(hub, token))
	}
	return "curl -fsSL " + JoinURL(hub, token)
}

// JoinCommandsFor builds the commands shown in "Add a host". fingerprint pins a
// self-signed hub certificate for agents, pin the same certificate's key for curl.
func JoinCommandsFor(hub, token, image, fingerprint, pin string) JoinCommands {
	fetch := OneLineFetch(hub, token, pin)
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
		Binary:     fmt.Sprintf("curl -fsSL https://raw.githubusercontent.com/kidyoh/tailbee/main/frontend/public/install.sh | sh\nsudo tailbee agent install --hub %s --token %s%s", hub, token, insecure),
		Kubernetes: kubectlCommand(hub, token, fingerprint),
		OneLine:    fetch + " | sudo sh",
		SSH:        sshCommand(hub, token, pin, fetch),
		CloudInit: fmt.Sprintf(`#cloud-config
# user-data for new servers: they join the hub on first boot (needs a token for many hosts)
runcmd:
  - %s
`, yamlQuote(fetch+" | sh")),
		Ansible: fmt.Sprintf(`# tailbee-agents.yml: ansible-playbook -i inventory tailbee-agents.yml
# (needs a token for many hosts)
- name: Tailbee agents
  hosts: all
  become: true
  tasks:
    - name: Install and connect the Tailbee agent
      ansible.builtin.shell: %s
      args:
        creates: /etc/systemd/system/tailbee-agent.service
`, yamlQuote(fetch+" | sh")),
	}
}

// sshCommand installs agents over SSH with this token, as whoever holds the SSH keys.
func sshCommand(hub, token, pin, fetch string) string {
	pinFlag := ""
	if pin != "" && strings.HasPrefix(hub, "https://") {
		pinFlag = " --pin '" + pin + "'"
	}
	return fmt.Sprintf("# with tailbee installed (the hub, your laptop), as the user whose SSH keys reach the servers:\n"+
		"tailbee hosts add --hub %s --token %s%s root@server-1 deploy@server-2\n"+
		"# or with plain ssh:\nfor h in server-1 server-2; do ssh \"$h\" \"%s | sudo sh\"; done",
		hub, token, pinFlag, strings.ReplaceAll(fetch, `"`, `\"`))
}

// yamlQuote double-quotes s for YAML.
func yamlQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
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
			return &struct{ Body JoinTokenCreated }{Body: JoinTokenCreated{Token: tok, Info: *info, Hub: hub, Commands: JoinCommandsFor(hub, tok, s.Image, s.TLSFingerprint, s.TLSPin)}}, nil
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
