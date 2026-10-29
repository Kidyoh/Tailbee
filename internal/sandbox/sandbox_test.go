package sandbox

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kidyoh/tailbee/internal/auth"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/sqlite"
)

func setup(t *testing.T) (*Sandbox, *sqlite.Store, *auth.Service) {
	t.Helper()
	st, err := sqlite.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	svc, err := auth.New(auth.Config{}, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	sb, err := New(Options{User: "demo", Password: "tailbee-demo"}, st, svc, nil)
	if err != nil {
		t.Fatal(err)
	}
	return sb, st, svc
}

func TestResetRemovesVisitorChangesAndSeeds(t *testing.T) {
	ctx := context.Background()
	sb, st, svc := setup(t)
	if err := sb.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	demo, err := st.UserByName(ctx, "demo")
	if err != nil || demo.Role != storage.RoleAdmin || !auth.CheckPassword(demo.PasswordHash, "tailbee-demo") {
		t.Fatalf("demo account not ready: %+v %v", demo, err)
	}

	// A visitor's changes: an extra user, a token, a rule, a channel and a saved search,
	// and the shared account demoted with another password.
	if _, err := svc.CreateUser(ctx, "visitor", "visitor-password", storage.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.CreateToken(ctx, &auth.Principal{UserID: demo.ID, Username: "demo", Role: storage.RoleAdmin, Via: "session"}, "mine", 0); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveRule(ctx, &storage.AlertRule{Name: "junk", Kind: "query", Query: "x", Comparator: ">", Threshold: 1, WindowSec: 60}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveChannel(ctx, &storage.Channel{Name: "junk", Type: "webhook", Config: map[string]string{"url": "https://example.org"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateSavedSearch(ctx, storage.SavedSearch{Name: "junk", Query: "x"}); err != nil {
		t.Fatal(err)
	}
	viewer := storage.RoleViewer
	if _, err := svc.UpdateUser(ctx, demo.ID, &viewer, nil); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetPassword(ctx, demo.ID, "someone-else-pw"); err != nil {
		t.Fatal(err)
	}

	if err := sb.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	users, _ := st.Users(ctx)
	if len(users) != 1 || users[0].Username != "demo" || users[0].Role != storage.RoleAdmin || !auth.CheckPassword(users[0].PasswordHash, "tailbee-demo") {
		t.Fatalf("users after reset: %+v", users)
	}
	if toks, _ := st.Tokens(ctx, demo.ID); len(toks) != 0 {
		t.Fatalf("tokens survived: %d", len(toks))
	}
	rules, _ := st.Rules(ctx)
	channels, _ := st.Channels(ctx)
	searches, _ := st.SavedSearches(ctx)
	if len(rules) != 3 || len(channels) != 2 || len(searches) != 3 {
		t.Fatalf("seed: %d rules, %d channels, %d searches", len(rules), len(channels), len(searches))
	}
	for _, r := range rules {
		if r.Name == "junk" {
			t.Fatal("visitor rule survived the reset")
		}
		if len(r.ChannelIDs) == 0 {
			t.Fatalf("seeded rule %q has no channels", r.Name)
		}
	}
	if sb.Info().NextReset.IsZero() {
		t.Fatal("next reset not set")
	}
}

func TestGuardRefusesSharedAccountChanges(t *testing.T) {
	sb, _, _ := setup(t)
	h := sb.Guard(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
	for _, c := range []struct {
		method, path string
		refused      bool
	}{
		{"POST", "/api/v1/auth/password", true},
		{"POST", "/api/v1/auth/sessions/revoke-others", true},
		{"DELETE", "/api/v1/auth/sessions/12", true},
		{"POST", "/api/v1/users", true},
		{"PATCH", "/api/v1/users/1", true},
		{"DELETE", "/api/v1/users/1", true},
		{"POST", "/api/v1/demo", true},
		{"POST", "/api/v1/hosts/tokens", true},
		{"POST", "/api/v1/agent/enroll", true},
		{"GET", "/api/v1/hosts", false},
		{"GET", "/api/v1/users", false},
		{"GET", "/api/v1/auth/sessions", false},
		{"POST", "/api/v1/auth/login", false},
		{"POST", "/api/v1/auth/logout", false},
		{"POST", "/api/v1/auth/tokens", false},
		{"POST", "/api/v1/alerts/rules", false},
		{"POST", "/api/v1/alerts/channels/1/test", false},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		if got := rec.Code == http.StatusForbidden; got != c.refused {
			t.Errorf("%s %s: status %d, refused=%v want %v", c.method, c.path, rec.Code, got, c.refused)
		}
	}
}

func TestNewRejectsWeakPassword(t *testing.T) {
	if _, err := New(Options{Password: "short"}, nil, nil, nil); err == nil {
		t.Fatal("want an error for a short sandbox password")
	}
}
