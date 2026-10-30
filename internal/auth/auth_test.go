package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/sqlite"
)

func newService(t *testing.T, cfg Config) (*Service, *sqlite.Store) {
	t.Helper()
	st, err := sqlite.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	s, err := New(cfg, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s, st
}

func TestPasswordHash(t *testing.T) {
	h, err := HashPassword("correct horse battery")
	if err != nil || !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("hash = %q, %v", h, err)
	}
	if !CheckPassword(h, "correct horse battery") || CheckPassword(h, "correct horse batterY") || CheckPassword("garbage", "x") {
		t.Fatal("password check is wrong")
	}
	if ValidatePassword("short") == nil || ValidatePassword("long enough!") != nil {
		t.Fatal("password policy is wrong")
	}
}

func TestSetupFlow(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, Config{SetupToken: "ABCDE-FGHJK"})
	if err := s.Bootstrap(ctx); err != nil || !s.SetupRequired() {
		t.Fatalf("setup should be required: %v", err)
	}
	if _, _, err := s.Setup(ctx, "WRONG-CODE0", "admin", "a long password", "1.2.3.4", ""); !errors.Is(err, ErrBadSetupToken) {
		t.Fatalf("wrong code: %v", err)
	}
	u, sess, err := s.Setup(ctx, " abcde-fghjk ", "admin", "a long password", "1.2.3.4", "test")
	if err != nil || u.Role != storage.RoleAdmin || sess == "" {
		t.Fatalf("setup: %+v %q %v", u, sess, err)
	}
	if s.SetupRequired() {
		t.Fatal("setup still required")
	}
	if _, _, err := s.Setup(ctx, "ABCDE-FGHJK", "evil", "a long password", "1.2.3.4", ""); !errors.Is(err, ErrSetupDone) {
		t.Fatalf("second setup: %v", err)
	}
	// a restart with an existing account does not reopen setup
	s2, _ := New(Config{}, s.store, nil)
	_ = s2.Bootstrap(ctx)
	if s2.SetupRequired() {
		t.Fatal("setup reopened after restart")
	}
}

func TestBootstrapAdminFromConfig(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, Config{AdminUser: "ops", AdminPassword: "from-the-environment"})
	if err := s.Bootstrap(ctx); err != nil || s.SetupRequired() {
		t.Fatalf("bootstrap: %v", err)
	}
	u, err := st.UserByName(ctx, "ops")
	if err != nil || u.Role != storage.RoleAdmin {
		t.Fatalf("admin = %+v, %v", u, err)
	}
	if _, _, err := s.Login(ctx, "OPS", "from-the-environment", "1.1.1.1", ""); err != nil {
		t.Fatalf("login (case-insensitive name): %v", err)
	}
}

func TestLoginRateLimit(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, Config{AdminPassword: "the right password"})
	_ = s.Bootstrap(ctx)
	now := time.Now()
	s.now, s.limit.now = func() time.Time { return now }, func() time.Time { return now }
	for i := 0; i < 5; i++ {
		if _, _, err := s.Login(ctx, "admin", "nope nope nope", "9.9.9.9", ""); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	_, _, _ = s.Login(ctx, "admin", "nope nope nope", "9.9.9.9", "")
	var rl *RateLimitError
	if _, _, err := s.Login(ctx, "admin", "the right password", "9.9.9.9", ""); !errors.As(err, &rl) {
		t.Fatalf("expected rate limit, got %v", err)
	}
	// other clients are unaffected
	if _, _, err := s.Login(ctx, "admin", "the right password", "8.8.8.8", ""); err != nil {
		t.Fatalf("other client: %v", err)
	}
	now = now.Add(rl.Wait + time.Second)
	if _, _, err := s.Login(ctx, "admin", "the right password", "9.9.9.9", ""); err != nil {
		t.Fatalf("after waiting: %v", err)
	}
	// unknown users fail the same way
	if _, _, err := s.Login(ctx, "ghost", "whatever123", "7.7.7.7", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unknown user: %v", err)
	}
}

func serve(s *Service) http.Handler {
	return s.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p := FromContext(r.Context()); p != nil {
			w.Header().Set("X-User", p.Username+"/"+p.Role+"/"+p.Via)
		}
		w.WriteHeader(http.StatusOK)
	}))
}

func do(h http.Handler, method, path string, mod func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	if mod != nil {
		mod(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestMiddlewareSessionsRolesAndCSRF(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, Config{AdminPassword: "admin password"})
	_ = s.Bootstrap(ctx)
	viewer, _ := s.CreateUser(ctx, "vera", "viewer password", storage.RoleViewer)
	_, adminSess, _ := s.Login(ctx, "admin", "admin password", "1.1.1.1", "")
	_, viewerSess, _ := s.Login(ctx, "vera", "viewer password", "1.1.1.2", "")
	h := serve(s)
	cookie := func(v string) func(*http.Request) {
		return func(r *http.Request) { r.AddCookie(&http.Cookie{Name: CookieName, Value: v}) }
	}

	for _, tc := range []struct {
		name, method, path string
		mod                func(*http.Request)
		want               int
	}{
		{"ui is public", "GET", "/", nil, 200},
		{"assets are public", "GET", "/assets/index.js", nil, 200},
		{"status is public", "GET", "/api/v1/auth/status", nil, 200},
		{"api needs auth", "GET", "/api/v1/containers", nil, 401},
		{"metrics need auth", "GET", "/metrics", nil, 401},
		{"bad cookie", "GET", "/api/v1/containers", cookie("forged"), 401},
		{"admin reads", "GET", "/api/v1/containers", cookie(adminSess), 200},
		{"viewer reads", "GET", "/api/v1/containers", cookie(viewerSess), 200},
		{"viewer cannot write", "POST", "/api/v1/alerts/rules", cookie(viewerSess), 403},
		{"viewer cannot list users", "GET", "/api/v1/users", cookie(viewerSess), 403},
		{"viewer saves searches", "POST", "/api/v1/searches", cookie(viewerSess), 200},
		{"viewer manages own tokens", "POST", "/api/v1/auth/tokens", cookie(viewerSess), 200},
		{"admin writes", "POST", "/api/v1/alerts/rules", cookie(adminSess), 200},
		{"cross-site write refused", "POST", "/api/v1/alerts/rules", func(r *http.Request) {
			cookie(adminSess)(r)
			r.Header.Set("Sec-Fetch-Site", "cross-site")
		}, 403},
		{"cross-origin write refused", "DELETE", "/api/v1/alerts/rules/1", func(r *http.Request) {
			cookie(adminSess)(r)
			r.Header.Set("Origin", "https://evil.example")
		}, 403},
		{"same-origin write allowed", "POST", "/api/v1/alerts/rules", func(r *http.Request) {
			cookie(adminSess)(r)
			r.Header.Set("Origin", "http://example.com")
		}, 200},
		{"cross-site login refused", "POST", "/api/v1/auth/login", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }, 403},
	} {
		if w := do(h, tc.method, tc.path, tc.mod); w.Code != tc.want {
			t.Errorf("%s: %s %s = %d, want %d", tc.name, tc.method, tc.path, w.Code, tc.want)
		}
	}

	// disabling a user ends their sessions
	disabled := true
	if _, err := s.UpdateUser(ctx, viewer.ID, nil, &disabled); err != nil {
		t.Fatal(err)
	}
	if w := do(h, "GET", "/api/v1/containers", cookie(viewerSess)); w.Code != 401 {
		t.Fatalf("disabled user still signed in: %d", w.Code)
	}
}

func TestAPITokens(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, Config{AdminPassword: "admin password"})
	_ = s.Bootstrap(ctx)
	u, _, _ := s.Login(ctx, "admin", "admin password", "1.1.1.1", "")
	p := &Principal{UserID: u.ID, Username: u.Username, Role: u.Role}
	tok, plain, err := s.CreateToken(ctx, p, "prometheus", time.Hour)
	if err != nil || !strings.HasPrefix(plain, "tbee_") || !strings.HasPrefix(plain, tok.Prefix) {
		t.Fatalf("token: %+v %q %v", tok, plain, err)
	}
	h := serve(s)
	bearer := func(v string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+v) }
	}
	if w := do(h, "GET", "/metrics", bearer(plain)); w.Code != 200 || w.Header().Get("X-User") != "admin/admin/token" {
		t.Fatalf("metrics with token: %d %q", w.Code, w.Header().Get("X-User"))
	}
	// tokens are not subject to the CSRF check (no ambient credentials)
	if w := do(h, "POST", "/api/v1/alerts/rules", func(r *http.Request) {
		bearer(plain)(r)
		r.Header.Set("Origin", "https://elsewhere.example")
	}); w.Code != 200 {
		t.Fatalf("token write: %d", w.Code)
	}
	if w := do(h, "GET", "/api/v1/containers", bearer("tbee_notarealtoken")); w.Code != 401 {
		t.Fatalf("bad token: %d", w.Code)
	}
	s.now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	if w := do(h, "GET", "/api/v1/containers", bearer(plain)); w.Code != 401 {
		t.Fatalf("expired token accepted: %d", w.Code)
	}
}

func TestLastAdminProtected(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, Config{AdminPassword: "admin password"})
	_ = s.Bootstrap(ctx)
	admin, _ := st.UserByName(ctx, "admin")
	viewer := storage.RoleViewer
	if _, err := s.UpdateUser(ctx, admin.ID, &viewer, nil); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("demote last admin: %v", err)
	}
	if err := s.DeleteUser(ctx, admin.ID); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("delete last admin: %v", err)
	}
	second, _ := s.CreateUser(ctx, "second", "another password", storage.RoleAdmin)
	if err := s.DeleteUser(ctx, admin.ID); err != nil {
		t.Fatalf("delete with another admin present: %v", err)
	}
	if err := s.DeleteUser(ctx, second.ID); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("delete new last admin: %v", err)
	}
}

func TestProxyMode(t *testing.T) {
	s, _ := newService(t, Config{Mode: ModeProxy, Proxy: ProxyConfig{Trusted: []string{"10.0.0.0/8"}, Admins: []string{"alice"}}})
	h := serve(s)
	from := func(addr, user string) func(*http.Request) {
		return func(r *http.Request) {
			r.RemoteAddr = addr + ":5555"
			r.Header.Set("Remote-User", user)
		}
	}
	if w := do(h, "GET", "/api/v1/containers", from("10.1.2.3", "alice")); w.Code != 200 || w.Header().Get("X-User") != "alice/admin/proxy" {
		t.Fatalf("alice: %d %q", w.Code, w.Header().Get("X-User"))
	}
	if w := do(h, "GET", "/api/v1/containers", from("10.1.2.3", "bob")); w.Header().Get("X-User") != "bob/viewer/proxy" {
		t.Fatalf("bob: %q", w.Header().Get("X-User"))
	}
	if w := do(h, "GET", "/api/v1/containers", from("203.0.113.9", "alice")); w.Code != 401 {
		t.Fatalf("untrusted peer accepted: %d", w.Code)
	}
}

func TestClientIPFromTrustedProxy(t *testing.T) {
	s, _ := newService(t, Config{Proxy: ProxyConfig{Trusted: []string{"10.0.0.1"}}})
	r := httptest.NewRequest("GET", "/api/v1/auth/status", nil)
	r.RemoteAddr = "10.0.0.1:1234"
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.5")
	r.Header.Set("X-Forwarded-Proto", "https")
	if c := s.client(r); c.IP != "203.0.113.5" || !c.Secure {
		t.Fatalf("client = %+v", c)
	}
	r.RemoteAddr = "198.51.100.1:1234" // not a trusted proxy: header ignored
	if c := s.client(r); c.IP != "198.51.100.1" || c.Secure {
		t.Fatalf("spoofed client = %+v", c)
	}
}

func TestNoneMode(t *testing.T) {
	s, _ := newService(t, Config{Mode: ModeNone})
	if w := do(serve(s), "POST", "/api/v1/alerts/rules", nil); w.Code != 200 {
		t.Fatalf("none mode: %d", w.Code)
	}
	// with no credentials at all, a cross-site page must still not be able to write
	if w := do(serve(s), "POST", "/api/v1/alerts/rules", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }); w.Code != 403 {
		t.Fatalf("none mode cross-site write: %d", w.Code)
	}
}

func TestSetupCodeUsedOnce(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, Config{SetupToken: "AAAAA-AAAAA"})
	_ = s.Bootstrap(ctx)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, _, _ = s.Setup(ctx, "AAAAA-AAAAA", fmt.Sprintf("admin%d", i), "a long password", fmt.Sprintf("10.0.0.%d", i), "")
		}(i)
	}
	wg.Wait()
	if n, _ := st.CountUsers(ctx); n != 1 {
		t.Fatalf("setup created %d admins", n)
	}
}

func TestSessionsAreCapped(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, Config{AdminPassword: "admin password"})
	_ = s.Bootstrap(ctx)
	var first string
	for i := 0; i < MaxSessionsPerUser+5; i++ {
		_, tok, err := s.Login(ctx, "admin", "admin password", "1.1.1.1", "")
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = tok
		}
	}
	u, _ := st.UserByName(ctx, "admin")
	list, _ := st.Sessions(ctx, u.ID)
	if len(list) != MaxSessionsPerUser {
		t.Fatalf("sessions = %d", len(list))
	}
	if x, _ := st.SessionByHash(ctx, hashToken(first)); x != nil {
		t.Fatal("oldest session survived")
	}
}
