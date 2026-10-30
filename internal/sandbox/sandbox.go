// Package sandbox runs Tailbee as a public demo: anyone can sign in with one shared admin
// account and try every page, while the things that would affect other visitors or the
// outside world are refused. Alert deliveries are switched off, the shared account's
// password and the user list can't be changed, each visitor only sees their own session,
// and whatever visitors create (rules, channels, saved searches, tokens, users) is wiped
// and replaced by sample content on a schedule.
package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/kidyoh/tailbee/internal/auth"
	"github.com/kidyoh/tailbee/internal/storage"
)

// DeliveryDisabled is the error every alert delivery reports in the sandbox.
const DeliveryDisabled = "not sent: alert delivery is switched off in the public demo"

// MaxSessions is the shared account's session cap: every visitor gets their own session.
const MaxSessions = 10_000

// Options configure the sandbox.
type Options struct {
	User     string
	Password string
	Reset    time.Duration // how often visitors' changes are wiped (default 24h)
}

// Store is the subset of the storage layer the sandbox resets and seeds.
type Store interface {
	Users(ctx context.Context) ([]storage.User, error)
	UserByName(ctx context.Context, name string) (*storage.User, error)
	DeleteUser(ctx context.Context, id int64) error
	Tokens(ctx context.Context, userID int64) ([]storage.APIToken, error)
	DeleteToken(ctx context.Context, userID, id int64) error
	Rules(ctx context.Context) ([]storage.AlertRule, error)
	SaveRule(ctx context.Context, r *storage.AlertRule) error
	DeleteRule(ctx context.Context, id int64) error
	Channels(ctx context.Context) ([]storage.Channel, error)
	SaveChannel(ctx context.Context, c *storage.Channel) error
	DeleteChannel(ctx context.Context, id int64) error
	SavedSearches(ctx context.Context) ([]storage.SavedSearch, error)
	CreateSavedSearch(ctx context.Context, ss storage.SavedSearch) (storage.SavedSearch, error)
	DeleteSavedSearch(ctx context.Context, id int64) error
}

// Accounts is the subset of the auth service the sandbox uses for the shared account.
type Accounts interface {
	CreateUser(ctx context.Context, username, password, role string) (*storage.User, error)
	UpdateUser(ctx context.Context, id int64, role *string, disabled *bool) (*storage.User, error)
	SetPassword(ctx context.Context, userID int64, password string) error
}

// Sandbox keeps the public demo in shape.
type Sandbox struct {
	opts     Options
	store    Store
	accounts Accounts
	log      *slog.Logger
	now      func() time.Time

	mu     sync.Mutex
	nextAt time.Time
}

// New validates the options. The shared password must pass the normal password rules.
func New(opts Options, store Store, accounts Accounts, log *slog.Logger) (*Sandbox, error) {
	if log == nil {
		log = slog.Default()
	}
	if opts.User == "" {
		opts.User = "demo"
	}
	if opts.Reset <= 0 {
		opts.Reset = 24 * time.Hour
	}
	if err := auth.ValidatePassword(opts.Password); err != nil {
		return nil, fmt.Errorf("sandbox password: %w", err)
	}
	return &Sandbox{opts: opts, store: store, accounts: accounts, log: log, now: time.Now}, nil
}

// Info is what the sign-in page shows so visitors can get in with one click.
type Info struct {
	Username  string    `json:"username"`
	Password  string    `json:"password"`
	NextReset time.Time `json:"nextReset" doc:"When visitors' changes are next wiped"`
}

// Info returns the shared credentials and the next reset time.
func (s *Sandbox) Info() Info {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Info{Username: s.opts.User, Password: s.opts.Password, NextReset: s.nextAt}
}

// Run resets every Reset interval until ctx ends. Call Reset first so a boot starts clean.
func (s *Sandbox) Run(ctx context.Context) {
	for {
		s.mu.Lock()
		wait := s.nextAt.Sub(s.now())
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(max(wait, time.Second)):
		}
		if err := s.Reset(ctx); err != nil {
			s.log.Error("sandbox: reset failed", "err", err)
			s.mu.Lock()
			s.nextAt = s.now().Add(time.Minute) // try again soon
			s.mu.Unlock()
		}
	}
}

// Reset removes what visitors created, makes sure the shared account works, and seeds
// sample alert rules, channels and saved searches.
func (s *Sandbox) Reset(ctx context.Context) error {
	if err := s.reset(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	s.nextAt = s.now().Add(s.opts.Reset)
	s.mu.Unlock()
	return nil
}

func (s *Sandbox) reset(ctx context.Context) error {
	demo, err := s.ensureAccount(ctx)
	if err != nil {
		return err
	}
	users, err := s.store.Users(ctx)
	if err != nil {
		return err
	}
	for _, u := range users {
		if u.ID != demo.ID {
			if err := s.store.DeleteUser(ctx, u.ID); err != nil {
				return err
			}
		}
	}
	tokens, err := s.store.Tokens(ctx, demo.ID)
	if err != nil {
		return err
	}
	for _, t := range tokens {
		if err := s.store.DeleteToken(ctx, demo.ID, t.ID); err != nil {
			return err
		}
	}
	rules, err := s.store.Rules(ctx)
	if err != nil {
		return err
	}
	for _, r := range rules {
		if err := s.store.DeleteRule(ctx, r.ID); err != nil {
			return err
		}
	}
	channels, err := s.store.Channels(ctx)
	if err != nil {
		return err
	}
	for _, c := range channels {
		if err := s.store.DeleteChannel(ctx, c.ID); err != nil {
			return err
		}
	}
	searches, err := s.store.SavedSearches(ctx)
	if err != nil {
		return err
	}
	for _, ss := range searches {
		if err := s.store.DeleteSavedSearch(ctx, ss.ID); err != nil {
			return err
		}
	}
	if err := s.seed(ctx); err != nil {
		return err
	}
	s.log.Info("sandbox: reset", "removed_users", len(users)-1, "removed_rules", len(rules), "removed_channels", len(channels),
		"removed_searches", len(searches), "removed_tokens", len(tokens))
	return nil
}

func (s *Sandbox) ensureAccount(ctx context.Context) (*storage.User, error) {
	u, err := s.store.UserByName(ctx, s.opts.User)
	if errors.Is(err, storage.ErrNotFound) {
		return s.accounts.CreateUser(ctx, s.opts.User, s.opts.Password, storage.RoleAdmin)
	}
	if err != nil {
		return nil, err
	}
	if u.Role != storage.RoleAdmin || u.Disabled {
		role, enabled := storage.RoleAdmin, false
		if u, err = s.accounts.UpdateUser(ctx, u.ID, &role, &enabled); err != nil {
			return nil, err
		}
	}
	if !auth.CheckPassword(u.PasswordHash, s.opts.Password) {
		if err := s.accounts.SetPassword(ctx, u.ID, s.opts.Password); err != nil {
			return nil, err
		}
	}
	return u, nil
}

// seed adds content so the alert and search pages are not empty. Channels point at
// placeholder addresses; nothing is ever sent from the sandbox.
func (s *Sandbox) seed(ctx context.Context) error {
	slack := &storage.Channel{Name: "Team Slack (demo)", Type: "slack", Enabled: true,
		Config: map[string]string{"webhook_url": "https://hooks.slack.com/services/T0000000/B0000000/demo-placeholder"}}
	hook := &storage.Channel{Name: "On-call webhook (demo)", Type: "webhook", Enabled: true,
		Config: map[string]string{"url": "https://example.com/tailbee-alerts", "secret": "demo-signing-secret"}}
	for _, c := range []*storage.Channel{slack, hook} {
		if err := s.store.SaveChannel(ctx, c); err != nil {
			return err
		}
	}
	rules := []*storage.AlertRule{
		{Name: "Incidents, high and above", Kind: "anomaly", MinSeverity: storage.SeverityHigh, Severity: storage.SeverityHigh, ChannelIDs: []int64{slack.ID, hook.ID}, Enabled: true},
		{Name: "API errors", Kind: "query", Query: "level:>=error container:api", Comparator: ">", Threshold: 40, WindowSec: 300,
			Severity: storage.SeverityHigh, ChannelIDs: []int64{slack.ID}, CooldownSec: 900, Enabled: true},
		{Name: "Worker stopped finishing jobs", Kind: "query", Query: `container:worker "job completed"`, Comparator: "<", Threshold: 1, WindowSec: 900,
			Severity: storage.SeverityMedium, ChannelIDs: []int64{hook.ID}, CooldownSec: 1800, QuietStart: "22:00", QuietEnd: "07:00", QuietTZ: "UTC", Enabled: true},
	}
	for _, r := range rules {
		if err := s.store.SaveRule(ctx, r); err != nil {
			return err
		}
	}
	for _, ss := range []storage.SavedSearch{
		{Name: "Errors in the last hour", Query: "level:>=error since:1h"},
		{Name: "Slow worker jobs", Query: "container:worker duration_ms:>1000"},
		{Name: "5xx at the gateway", Query: `container:gateway /" 5\d\d /`},
	} {
		if _, err := s.store.CreateSavedSearch(ctx, ss); err != nil {
			return err
		}
	}
	return nil
}

// refused lists requests visitors can't make: they would lock out or sign out other
// visitors, or stop the demo for everyone.
func refused(method, path string) string {
	switch {
	case method == http.MethodPost && path == "/api/v1/auth/password":
		return "The demo account's password can't be changed."
	case path == "/api/v1/auth/sessions/revoke-others" || (method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/auth/sessions/")):
		return "Other visitors share this account, so their sessions can't be signed out."
	case method != http.MethodGet && method != http.MethodHead && (path == "/api/v1/users" || strings.HasPrefix(path, "/api/v1/users/")):
		return "Accounts can't be added or changed in the public demo."
	case method == http.MethodPost && path == "/api/v1/demo":
		return "Demo mode stays on in the public demo."
	case strings.HasPrefix(path, "/api/v1/agent/") || strings.HasPrefix(path, "/join/") || (method != http.MethodGet && strings.HasPrefix(path, "/api/v1/hosts")):
		return "Hosts can't join the public demo; install Tailbee to connect your own."
	}
	return ""
}

// Guard refuses the requests listed in refused with 403 and a message the UI shows.
func (s *Sandbox) Guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if msg := refused(r.Method, r.URL.Path); msg != "" {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]any{"title": "Forbidden", "status": http.StatusForbidden, "detail": msg + " This is the public demo; everything else works."})
			return
		}
		next.ServeHTTP(w, r)
	})
}
