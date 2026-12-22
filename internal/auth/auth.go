// Package auth authenticates users of the web UI and API.
//
// Three modes:
//   - local (default): accounts stored in Tailbee, browser sessions in an HttpOnly cookie,
//     API tokens as bearer tokens for scripts and Prometheus. The first admin is created
//     from TAILBEE_ADMIN_USER/TAILBEE_ADMIN_PASSWORD or through a setup page that requires a
//     one-time code printed in the server log.
//   - proxy: a trusted reverse proxy (Authelia, Authentik, oauth2-proxy…) authenticates and
//     passes the username in a header; requests from other addresses are rejected.
//   - none: no authentication (for a private network or another gateway in front).
package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kidyoh/tailbee/internal/storage"
)

// Modes.
const (
	ModeLocal = "local"
	ModeProxy = "proxy"
	ModeNone  = "none"
)

// CookieName holds the session token.
const CookieName = "tailbee_session"

// TokenPrefix starts every API token so it is recognisable (and greppable by secret
// scanners).
const TokenPrefix = "tbee_"

// Config tunes authentication.
type Config struct {
	Mode       string
	SessionTTL time.Duration
	// Bootstrap admin (local mode): created on start when no user exists.
	AdminUser     string
	AdminPassword string
	// SetupToken fixes the one-time setup code instead of generating one (automation).
	SetupToken string
	// MetricsPublic leaves /metrics open; otherwise it needs a session or API token.
	MetricsPublic bool
	// SecureCookie forces the Secure flag; otherwise it is set for HTTPS requests.
	SecureCookie bool
	// MaxSessions caps concurrent sessions per user (default MaxSessionsPerUser). The
	// public demo raises it, since every visitor shares one account.
	MaxSessions int
	Proxy       ProxyConfig
}

// ProxyConfig configures trusted-header authentication.
type ProxyConfig struct {
	Header      string   // default Remote-User
	Trusted     []string // CIDRs allowed to set the header; default loopback only
	DefaultRole string   // role for users seen for the first time; default viewer
	Admins      []string // usernames that are always admins
}

// Store persists users, sessions and tokens.
type Store interface {
	CountUsers(ctx context.Context) (int, error)
	CreateUser(ctx context.Context, u *storage.User) error
	UpdateUser(ctx context.Context, u *storage.User) error
	DeleteUser(ctx context.Context, id int64) error
	UserByID(ctx context.Context, id int64) (*storage.User, error)
	UserByName(ctx context.Context, name string) (*storage.User, error)
	Users(ctx context.Context) ([]storage.User, error)
	CreateSession(ctx context.Context, s *storage.Session) error
	SessionByHash(ctx context.Context, hash []byte) (*storage.Session, error)
	Sessions(ctx context.Context, userID int64) ([]storage.Session, error)
	TouchSession(ctx context.Context, id int64, lastSeen, expires time.Time) error
	DeleteSessions(ctx context.Context, userID, id, keep int64) (int64, error)
	TrimSessions(ctx context.Context, userID int64, keep int) error
	PruneSessions(ctx context.Context, now time.Time) error
	CreateToken(ctx context.Context, t *storage.APIToken) error
	TokenByHash(ctx context.Context, hash []byte) (*storage.APIToken, error)
	Tokens(ctx context.Context, userID int64) ([]storage.APIToken, error)
	TouchToken(ctx context.Context, id int64, at time.Time) error
	DeleteToken(ctx context.Context, userID, id int64) error
}

// Principal is the authenticated caller.
type Principal struct {
	UserID    int64
	Username  string
	Role      string
	Via       string // session, token, proxy, none
	SessionID int64
	TokenID   int64
}

// Admin reports whether the caller may change things.
func (p *Principal) Admin() bool { return p != nil && p.Role == storage.RoleAdmin }

// Errors.
var (
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrRateLimited        = errors.New("too many attempts")
	ErrSetupDone          = errors.New("setup is already complete")
	ErrBadSetupToken      = errors.New("invalid setup code")
	ErrLastAdmin          = errors.New("at least one active admin must remain")
)

// RateLimitError carries how long to wait.
type RateLimitError struct{ Wait time.Duration }

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("too many attempts; try again in %s", e.Wait.Round(time.Second))
}
func (e *RateLimitError) Unwrap() error { return ErrRateLimited }

// Service implements authentication.
type Service struct {
	cfg     Config
	store   Store
	log     *slog.Logger
	now     func() time.Time
	limit   *limiter
	trusted []netip.Prefix

	mu         sync.Mutex
	setupToken string               // non-empty while local mode has no users
	setupMu    sync.Mutex           // serializes Setup so the code is used exactly once
	links      map[string]time.Time // hashed one-time sign-in codes → expiry
}

// New creates the service.
func New(cfg Config, store Store, log *slog.Logger) (*Service, error) {
	if cfg.Mode == "" {
		cfg.Mode = ModeLocal
	}
	if cfg.Mode != ModeLocal && cfg.Mode != ModeProxy && cfg.Mode != ModeNone {
		return nil, fmt.Errorf("auth mode must be local, proxy or none (got %q)", cfg.Mode)
	}
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = 30 * 24 * time.Hour
	}
	if cfg.Proxy.Header == "" {
		cfg.Proxy.Header = "Remote-User"
	}
	if cfg.Proxy.DefaultRole == "" {
		cfg.Proxy.DefaultRole = storage.RoleViewer
	}
	if !validRole(cfg.Proxy.DefaultRole) {
		return nil, fmt.Errorf("auth proxy default role must be admin or viewer")
	}
	if len(cfg.Proxy.Trusted) == 0 {
		cfg.Proxy.Trusted = []string{"127.0.0.1/32", "::1/128"}
	}
	if log == nil {
		log = slog.Default()
	}
	s := &Service{cfg: cfg, store: store, log: log, now: time.Now, limit: newLimiter()}
	for _, c := range cfg.Proxy.Trusted {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if !strings.Contains(c, "/") {
			if a, err := netip.ParseAddr(c); err == nil {
				c = netip.PrefixFrom(a, a.BitLen()).String()
			}
		}
		p, err := netip.ParsePrefix(c)
		if err != nil {
			return nil, fmt.Errorf("auth proxy trusted %q: %w", c, err)
		}
		s.trusted = append(s.trusted, p.Masked())
	}
	return s, nil
}

func validRole(r string) bool { return r == storage.RoleAdmin || r == storage.RoleViewer }

// Mode returns the configured mode.
func (s *Service) Mode() string { return s.cfg.Mode }

// MetricsPublic reports whether /metrics is open.
func (s *Service) MetricsPublic() bool { return s.cfg.MetricsPublic || s.cfg.Mode == ModeNone }

// Bootstrap prepares local mode: creates the configured admin, or generates the one-time
// setup code when no account exists yet.
func (s *Service) Bootstrap(ctx context.Context) error {
	if s.cfg.Mode != ModeLocal {
		return nil
	}
	n, err := s.store.CountUsers(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	if s.cfg.AdminPassword != "" {
		name := s.cfg.AdminUser
		if name == "" {
			name = "admin"
		}
		if _, err := s.CreateUser(ctx, name, s.cfg.AdminPassword, storage.RoleAdmin); err != nil {
			return fmt.Errorf("create admin from TAILBEE_ADMIN_PASSWORD: %w", err)
		}
		s.log.Info("auth: created admin account from configuration", "user", name)
		return nil
	}
	tok := s.cfg.SetupToken
	if tok == "" {
		tok = randomSetupCode()
	}
	s.mu.Lock()
	s.setupToken = tok
	s.mu.Unlock()
	return nil
}

// SetupCode returns the pending one-time setup code ("" once setup is done).
func (s *Service) SetupCode() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.setupToken
}

func randomSetupCode() string {
	// 10 characters from an unambiguous alphabet, shown as XXXXX-XXXXX
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	raw := []byte(randomToken(16))
	out := make([]byte, 0, 11)
	for i := 0; i < 10; i++ {
		if i == 5 {
			out = append(out, '-')
		}
		out = append(out, alphabet[int(raw[i])%len(alphabet)])
	}
	return string(out)
}

// SetupRequired reports whether the first admin still has to be created.
func (s *Service) SetupRequired() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.setupToken != ""
}

// Setup creates the first admin with the one-time code and returns a session token.
func (s *Service) Setup(ctx context.Context, code, username, password, ip, ua string) (*storage.User, string, error) {
	if ok, wait := s.limit.Allow("setup:" + ip); !ok {
		return nil, "", &RateLimitError{Wait: wait}
	}
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	s.mu.Lock()
	tok := s.setupToken
	s.mu.Unlock()
	if tok == "" {
		return nil, "", ErrSetupDone
	}
	norm := func(x string) string { return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(x), " ", "")) }
	if subtle.ConstantTimeCompare([]byte(norm(code)), []byte(norm(tok))) != 1 {
		s.limit.Fail("setup:" + ip)
		return nil, "", ErrBadSetupToken
	}
	u, err := s.CreateUser(ctx, username, password, storage.RoleAdmin)
	if err != nil {
		return nil, "", err
	}
	s.mu.Lock()
	s.setupToken = ""
	s.mu.Unlock()
	s.limit.Success("setup:" + ip)
	s.log.Info("auth: setup complete", "admin", u.Username)
	sess, err := s.newSession(ctx, u, ip, ua)
	return u, sess, err
}

// CreateUser validates and stores a new local account.
func (s *Service) CreateUser(ctx context.Context, username, password, role string) (*storage.User, error) {
	username = strings.TrimSpace(username)
	if err := ValidateUsername(username); err != nil {
		return nil, err
	}
	if !validRole(role) {
		return nil, errors.New("role must be admin or viewer")
	}
	if err := ValidatePassword(password); err != nil {
		return nil, err
	}
	h, err := HashPassword(password)
	if err != nil {
		return nil, err
	}
	u := &storage.User{Username: username, Role: role, PasswordHash: h, CreatedAt: s.now().UTC()}
	return u, s.store.CreateUser(ctx, u)
}

// ValidateUsername allows 1–64 letters, digits and . _ - @.
func ValidateUsername(name string) error {
	if name == "" || len(name) > 64 {
		return errors.New("username must be 1–64 characters")
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._-@", r)) {
			return errors.New("username may contain letters, digits and . _ - @")
		}
	}
	return nil
}

// Login checks credentials and returns a new session token.
func (s *Service) Login(ctx context.Context, username, password, ip, ua string) (*storage.User, string, error) {
	if s.cfg.Mode != ModeLocal {
		return nil, "", errors.New("password login is disabled in " + s.cfg.Mode + " mode")
	}
	key := "login:" + ip
	if ok, wait := s.limit.Allow(key); !ok {
		return nil, "", &RateLimitError{Wait: wait}
	}
	u, err := s.store.UserByName(ctx, strings.TrimSpace(username))
	if errors.Is(err, storage.ErrNotFound) {
		CheckPassword(dummyHash, password)
		s.limit.Fail(key)
		return nil, "", ErrInvalidCredentials
	}
	if err != nil {
		return nil, "", err
	}
	if !CheckPassword(u.PasswordHash, password) || u.Disabled {
		s.limit.Fail(key)
		return nil, "", ErrInvalidCredentials
	}
	s.limit.Success(key)
	u.LastLogin = s.now().UTC()
	_ = s.store.UpdateUser(ctx, u)
	sess, err := s.newSession(ctx, u, ip, ua)
	return u, sess, err
}

func (s *Service) newSession(ctx context.Context, u *storage.User, ip, ua string) (string, error) {
	tok := randomToken(32)
	now := s.now().UTC()
	if len(ua) > 256 {
		ua = ua[:256]
	}
	if err := s.store.CreateSession(ctx, &storage.Session{UserID: u.ID, Hash: hashToken(tok), CreatedAt: now, LastSeen: now, ExpiresAt: now.Add(s.cfg.SessionTTL), IP: ip, UserAgent: ua}); err != nil {
		return "", err
	}
	// bound the table: scripts that log in on every run would otherwise pile up sessions
	limit := s.cfg.MaxSessions
	if limit <= 0 {
		limit = MaxSessionsPerUser
	}
	return tok, s.store.TrimSessions(ctx, u.ID, limit)
}

// MaxSessionsPerUser caps concurrent sessions; the least recently used are signed out.
const MaxSessionsPerUser = 50

// Logout deletes the session behind a cookie value.
func (s *Service) Logout(ctx context.Context, p *Principal) {
	if p != nil && p.SessionID != 0 {
		_, _ = s.store.DeleteSessions(ctx, p.UserID, p.SessionID, 0)
	}
}

// ChangePassword checks the current password, sets the new one and signs out other
// sessions.
func (s *Service) ChangePassword(ctx context.Context, p *Principal, current, next string) error {
	u, err := s.store.UserByID(ctx, p.UserID)
	if err != nil {
		return err
	}
	key := "password:" + u.Username
	if ok, wait := s.limit.Allow(key); !ok {
		return &RateLimitError{Wait: wait}
	}
	if !CheckPassword(u.PasswordHash, current) {
		s.limit.Fail(key)
		return errors.New("current password is incorrect")
	}
	s.limit.Success(key)
	if err := ValidatePassword(next); err != nil {
		return err
	}
	if u.PasswordHash, err = HashPassword(next); err != nil {
		return err
	}
	if err := s.store.UpdateUser(ctx, u); err != nil {
		return err
	}
	_, err = s.store.DeleteSessions(ctx, u.ID, 0, p.SessionID)
	return err
}

// SetPassword replaces a user's password (admin action or CLI recovery) and signs them out
// everywhere.
func (s *Service) SetPassword(ctx context.Context, userID int64, password string) error {
	if err := ValidatePassword(password); err != nil {
		return err
	}
	u, err := s.store.UserByID(ctx, userID)
	if err != nil {
		return err
	}
	if u.PasswordHash, err = HashPassword(password); err != nil {
		return err
	}
	if err := s.store.UpdateUser(ctx, u); err != nil {
		return err
	}
	_, err = s.store.DeleteSessions(ctx, u.ID, 0, 0)
	return err
}

// UpdateUser changes role or disabled state, keeping at least one active admin.
func (s *Service) UpdateUser(ctx context.Context, id int64, role *string, disabled *bool) (*storage.User, error) {
	u, err := s.store.UserByID(ctx, id)
	if err != nil {
		return nil, err
	}
	next := *u
	if role != nil {
		if !validRole(*role) {
			return nil, errors.New("role must be admin or viewer")
		}
		next.Role = *role
	}
	if disabled != nil {
		next.Disabled = *disabled
	}
	if u.Role == storage.RoleAdmin && !u.Disabled && (next.Role != storage.RoleAdmin || next.Disabled) {
		if err := s.ensureAnotherAdmin(ctx, id); err != nil {
			return nil, err
		}
	}
	if err := s.store.UpdateUser(ctx, &next); err != nil {
		return nil, err
	}
	if next.Disabled {
		_, _ = s.store.DeleteSessions(ctx, id, 0, 0)
	}
	return &next, nil
}

// DeleteUser removes an account, keeping at least one active admin.
func (s *Service) DeleteUser(ctx context.Context, id int64) error {
	u, err := s.store.UserByID(ctx, id)
	if err != nil {
		return err
	}
	if u.Role == storage.RoleAdmin && !u.Disabled {
		if err := s.ensureAnotherAdmin(ctx, id); err != nil {
			return err
		}
	}
	return s.store.DeleteUser(ctx, id)
}

func (s *Service) ensureAnotherAdmin(ctx context.Context, except int64) error {
	users, err := s.store.Users(ctx)
	if err != nil {
		return err
	}
	for _, u := range users {
		if u.ID != except && u.Role == storage.RoleAdmin && !u.Disabled {
			return nil
		}
	}
	return ErrLastAdmin
}

// CreateToken issues an API token for the caller; the plain value is returned only once.
func (s *Service) CreateToken(ctx context.Context, p *Principal, name string, ttl time.Duration) (*storage.APIToken, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return nil, "", errors.New("token name must be 1–100 characters")
	}
	plain := TokenPrefix + randomToken(32)
	t := &storage.APIToken{UserID: p.UserID, Name: name, Prefix: plain[:len(TokenPrefix)+6], Hash: hashToken(plain), CreatedAt: s.now().UTC()}
	if ttl > 0 {
		t.ExpiresAt = t.CreatedAt.Add(ttl)
	}
	return t, plain, s.store.CreateToken(ctx, t)
}

// Authenticate resolves the caller of r. It returns (nil, nil) when the request carries no
// valid credentials.
func (s *Service) Authenticate(r *http.Request) (*Principal, error) {
	ctx := r.Context()
	switch s.cfg.Mode {
	case ModeNone:
		return &Principal{Username: "anonymous", Role: storage.RoleAdmin, Via: ModeNone}, nil
	case ModeProxy:
		if p, err := s.fromBearer(r); p != nil || err != nil {
			return p, err
		}
		return s.fromProxy(r)
	}
	if p, err := s.fromBearer(r); p != nil || err != nil {
		return p, err
	}
	c, err := r.Cookie(CookieName)
	if err != nil || c.Value == "" {
		return nil, nil
	}
	sess, err := s.store.SessionByHash(ctx, hashToken(c.Value))
	if errors.Is(err, storage.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	now := s.now()
	if now.After(sess.ExpiresAt) {
		_, _ = s.store.DeleteSessions(ctx, sess.UserID, sess.ID, 0)
		return nil, nil
	}
	u, err := s.store.UserByID(ctx, sess.UserID)
	if err != nil || u.Disabled {
		return nil, nil
	}
	// sliding expiry, written at most every 10 minutes
	if now.Sub(sess.LastSeen) > 10*time.Minute {
		_ = s.store.TouchSession(ctx, sess.ID, now, now.Add(s.cfg.SessionTTL))
	}
	return &Principal{UserID: u.ID, Username: u.Username, Role: u.Role, Via: "session", SessionID: sess.ID}, nil
}

func (s *Service) fromBearer(r *http.Request) (*Principal, error) {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return nil, nil
	}
	tok := strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	if !strings.HasPrefix(tok, TokenPrefix) {
		return nil, nil
	}
	t, err := s.store.TokenByHash(r.Context(), hashToken(tok))
	if errors.Is(err, storage.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	now := s.now()
	if !t.ExpiresAt.IsZero() && now.After(t.ExpiresAt) {
		return nil, nil
	}
	u, err := s.store.UserByID(r.Context(), t.UserID)
	if err != nil || u.Disabled {
		return nil, nil
	}
	if now.Sub(t.LastUsed) > time.Minute {
		_ = s.store.TouchToken(r.Context(), t.ID, now)
	}
	return &Principal{UserID: u.ID, Username: u.Username, Role: u.Role, Via: "token", TokenID: t.ID}, nil
}

func (s *Service) fromProxy(r *http.Request) (*Principal, error) {
	name := strings.TrimSpace(r.Header.Get(s.cfg.Proxy.Header))
	if name == "" || !s.trustedPeer(r) {
		return nil, nil
	}
	ctx := r.Context()
	u, err := s.store.UserByName(ctx, name)
	if errors.Is(err, storage.ErrNotFound) {
		role := s.cfg.Proxy.DefaultRole
		if slices.Contains(s.cfg.Proxy.Admins, name) {
			role = storage.RoleAdmin
		}
		h, _ := HashPassword(RandomPassword()) // proxy users never log in with a password
		u = &storage.User{Username: name, Role: role, PasswordHash: h, CreatedAt: s.now().UTC()}
		if err := s.store.CreateUser(ctx, u); err != nil {
			if u, err = s.store.UserByName(ctx, name); err != nil { // created concurrently
				return nil, err
			}
		} else {
			s.log.Info("auth: provisioned proxy user", "user", name, "role", role)
		}
	} else if err != nil {
		return nil, err
	}
	if u.Disabled {
		return nil, nil
	}
	role := u.Role
	if slices.Contains(s.cfg.Proxy.Admins, u.Username) {
		role = storage.RoleAdmin
	}
	return &Principal{UserID: u.ID, Username: u.Username, Role: role, Via: ModeProxy}, nil
}

func (s *Service) trustedPeer(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	a, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	a = a.Unmap()
	for _, p := range s.trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// Store exposes the backing store for read-only listings in the API layer.
func (s *Service) Store() Store { return s.store }

// Prune removes expired sessions and tokens; run it periodically.
func (s *Service) Prune(ctx context.Context) { _ = s.store.PruneSessions(ctx, s.now()) }

// Start prunes expired credentials every hour until ctx ends.
func (s *Service) Start(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	s.Prune(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.Prune(ctx)
		}
	}
}
