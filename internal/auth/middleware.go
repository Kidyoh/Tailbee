package auth

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
)

type ctxKey int

const (
	principalKey ctxKey = iota
	clientKey
)

// Client describes the remote end of a request.
type Client struct {
	IP        string
	UserAgent string
	Secure    bool // reached over HTTPS (directly or via a trusted proxy)
}

// FromContext returns the authenticated caller, if any.
func FromContext(ctx context.Context) *Principal {
	p, _ := ctx.Value(principalKey).(*Principal)
	return p
}

// WithPrincipal attaches a caller to ctx (used by tests and internal callers).
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

// ClientFromContext returns the client info recorded by the middleware.
func ClientFromContext(ctx context.Context) Client {
	c, _ := ctx.Value(clientKey).(Client)
	return c
}

// publicAPI paths answer without authentication.
func publicAPI(path string) bool {
	switch path {
	case "/api/v1/auth/status", "/api/v1/auth/login", "/api/v1/auth/setup", "/api/v1/docs":
		return true
	}
	// The agent protocol authenticates agents with their own credentials (internal/fleet).
	return strings.HasPrefix(path, "/api/v1/openapi") || strings.HasPrefix(path, "/api/v1/schemas/") || strings.HasPrefix(path, "/api/v1/agent/")
}

// viewerWrites lists the state-changing endpoints open to viewers: their own account,
// sessions and tokens, and saved searches.
func viewerWrites(path string) bool {
	return strings.HasPrefix(path, "/api/v1/auth/") || path == "/api/v1/searches" || strings.HasPrefix(path, "/api/v1/searches/")
}

// adminReads lists read endpoints that only admins may see.
func adminReads(path string) bool {
	return path == "/api/v1/users" || strings.HasPrefix(path, "/api/v1/users/") || path == "/api/v1/hosts/tokens"
}

func unsafeMethod(m string) bool {
	return m != http.MethodGet && m != http.MethodHead && m != http.MethodOptions
}

// Middleware authenticates /api and /metrics and enforces roles. The UI's static files and
// /healthz stay public.
func (s *Service) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		isAPI := strings.HasPrefix(path, "/api/")
		isMetrics := path == "/metrics"
		if !isAPI && !isMetrics {
			next.ServeHTTP(w, r)
			return
		}
		client := s.client(r)
		ctx := context.WithValue(r.Context(), clientKey, client)
		r = r.WithContext(ctx)

		p, err := s.Authenticate(r)
		if err != nil {
			problem(w, http.StatusInternalServerError, "authentication failed")
			return
		}
		if p != nil {
			r = r.WithContext(WithPrincipal(r.Context(), p))
		}

		if isMetrics {
			if p == nil && !s.MetricsPublic() {
				w.Header().Set("WWW-Authenticate", `Bearer realm="tailbee"`)
				http.Error(w, "unauthorized: use an API token (Authorization: Bearer tbee_…)", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
			return
		}

		// Browsers attach ambient credentials (the session cookie, a proxy's cookie, or none
		// at all with auth off) to cross-site requests too; refuse state changes that do not
		// come from Tailbee's own pages. Bearer tokens are never sent implicitly.
		if unsafeMethod(r.Method) && (p == nil || p.Via != "token") && !sameOrigin(r) {
			problem(w, http.StatusForbidden, "cross-site request refused")
			return
		}
		if publicAPI(path) {
			next.ServeHTTP(w, r)
			return
		}
		if p == nil {
			problem(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if !p.Admin() && ((unsafeMethod(r.Method) && !viewerWrites(path)) || adminReads(path)) {
			problem(w, http.StatusForbidden, "this action needs the admin role")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sameOrigin uses Fetch Metadata when the browser sends it, else the Origin header.
// Requests with neither (curl, scripts) are not cross-site browser requests.
func sameOrigin(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
		return site == "same-origin" || site == "none"
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	host := r.Host
	if fh := r.Header.Get("X-Forwarded-Host"); fh != "" {
		host = fh
	}
	return strings.EqualFold(u.Host, host)
}

// client resolves the caller's address, honouring X-Forwarded-For only from trusted
// proxies (so a client cannot spoof its address to dodge the login limiter).
func (s *Service) client(r *http.Request) Client {
	c := Client{UserAgent: r.UserAgent(), Secure: r.TLS != nil || s.cfg.SecureCookie}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	c.IP = host
	if !s.trustedPeer(r) {
		return c
	}
	if strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		c.Secure = true
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			ip := strings.TrimSpace(parts[i])
			a, err := netip.ParseAddr(ip)
			if err != nil {
				break
			}
			c.IP = ip
			if !s.isTrusted(a.Unmap()) {
				break
			}
		}
	}
	return c
}

func (s *Service) isTrusted(a netip.Addr) bool {
	for _, p := range s.trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// SessionCookie builds the cookie for a new session (empty value clears it).
func (s *Service) SessionCookie(value string, secure bool) http.Cookie {
	c := http.Cookie{Name: CookieName, Value: value, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: secure}
	if value == "" {
		c.MaxAge = -1
	} else {
		c.MaxAge = int(s.cfg.SessionTTL.Seconds())
	}
	return c
}

func problem(w http.ResponseWriter, status int, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"title": http.StatusText(status), "status": status, "detail": detail})
}
