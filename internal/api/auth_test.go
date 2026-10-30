package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/kidyoh/tailbee/internal/api"
	"github.com/kidyoh/tailbee/internal/auth"
	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/registry"
	"github.com/kidyoh/tailbee/internal/server"
	"github.com/kidyoh/tailbee/internal/storage/sqlite"
)

type authEnv struct {
	url    string
	client *http.Client // keeps the session cookie
}

func setupAuth(t *testing.T) *authEnv {
	t.Helper()
	st, err := sqlite.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	svc, err := auth.New(auth.Config{SetupToken: "AAAAA-BBBBB"}, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Bootstrap(context.Background()); err != nil {
		t.Fatal(err)
	}
	h := server.New(api.Deps{Version: "test", Store: st, Registry: registry.New(), Hub: ingest.NewHub(), Meter: ingest.NewMeter(), Auth: svc})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	return &authEnv{url: srv.URL, client: &http.Client{Jar: jar}}
}

func (e *authEnv) call(t *testing.T, c *http.Client, method, path string, body any, out any) int {
	t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, e.url+path, rd)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		_ = json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

func TestAuthEndpoints(t *testing.T) {
	e := setupAuth(t)
	admin := e.client
	var status struct {
		Mode          string
		SetupRequired bool
		User          *struct{ Username, Role string }
	}
	if code := e.call(t, admin, "GET", "/api/v1/auth/status", nil, &status); code != 200 || !status.SetupRequired || status.User != nil {
		t.Fatalf("status = %d %+v", code, status)
	}
	if code := e.call(t, admin, "GET", "/api/v1/containers", nil, nil); code != 401 {
		t.Fatalf("unauthenticated containers = %d", code)
	}
	if code := e.call(t, admin, "POST", "/api/v1/auth/setup", map[string]string{"code": "AAAAA-BBBBB", "username": "root", "password": "short"}, nil); code != 400 {
		t.Fatalf("weak password accepted: %d", code)
	}
	if code := e.call(t, admin, "POST", "/api/v1/auth/setup", map[string]string{"code": "aaaaa-bbbbb", "username": "root", "password": "long enough password"}, nil); code != 200 {
		t.Fatalf("setup = %d", code)
	}
	if code := e.call(t, admin, "GET", "/api/v1/auth/status", nil, &status); code != 200 || status.SetupRequired || status.User == nil || status.User.Role != "admin" {
		t.Fatalf("after setup = %d %+v", code, status)
	}
	if code := e.call(t, admin, "GET", "/api/v1/containers", nil, nil); code != 200 {
		t.Fatalf("authenticated containers = %d", code)
	}

	// users: create a viewer, who can read but not write
	var u struct{ ID int64 }
	if code := e.call(t, admin, "POST", "/api/v1/users", map[string]string{"username": "vic", "password": "viewer password", "role": "viewer"}, &u); code != 201 {
		t.Fatalf("create user = %d", code)
	}
	if code := e.call(t, admin, "POST", "/api/v1/users", map[string]string{"username": "VIC", "password": "viewer password", "role": "viewer"}, nil); code != 409 {
		t.Fatalf("duplicate user = %d", code)
	}
	jar, _ := cookiejar.New(nil)
	viewer := &http.Client{Jar: jar}
	if code := e.call(t, viewer, "POST", "/api/v1/auth/login", map[string]string{"username": "vic", "password": "viewer password"}, nil); code != 200 {
		t.Fatalf("viewer login = %d", code)
	}
	if code := e.call(t, viewer, "GET", "/api/v1/searches", nil, nil); code != 200 {
		t.Fatalf("viewer read = %d", code)
	}
	if code := e.call(t, viewer, "POST", "/api/v1/alerts/rules", map[string]any{"name": "x", "kind": "anomaly"}, nil); code != 403 {
		t.Fatalf("viewer write = %d", code)
	}
	if code := e.call(t, viewer, "POST", "/api/v1/searches", map[string]string{"name": "mine", "query": "level:error"}, nil); code != 200 && code != 201 {
		t.Fatalf("viewer saved search = %d", code)
	}
	var tok struct{ Value string }
	if code := e.call(t, viewer, "POST", "/api/v1/auth/tokens", map[string]any{"name": "cli"}, &tok); code != 201 || !strings.HasPrefix(tok.Value, "tbee_") {
		t.Fatalf("viewer token = %d %q", code, tok.Value)
	}
	// password change signs out other sessions but keeps this one
	if code := e.call(t, viewer, "POST", "/api/v1/auth/password", map[string]string{"current": "wrong password", "new": "a newer password"}, nil); code != 400 {
		t.Fatalf("wrong current password = %d", code)
	}
	if code := e.call(t, viewer, "POST", "/api/v1/auth/password", map[string]string{"current": "viewer password", "new": "a newer password"}, nil); code != 204 {
		t.Fatalf("change password = %d", code)
	}
	if code := e.call(t, viewer, "GET", "/api/v1/auth/me", nil, nil); code != 200 {
		t.Fatalf("session after own password change = %d", code)
	}

	// admin guards
	var me struct{ ID int64 }
	e.call(t, admin, "GET", "/api/v1/auth/me", nil, &me)
	if code := e.call(t, admin, "DELETE", "/api/v1/users/"+itoa(me.ID), nil, nil); code != 400 {
		t.Fatalf("self delete = %d", code)
	}
	if code := e.call(t, admin, "PATCH", "/api/v1/users/"+itoa(me.ID), map[string]string{"role": "viewer"}, nil); code != 409 {
		t.Fatalf("demote last admin = %d", code)
	}
	if code := e.call(t, admin, "PATCH", "/api/v1/users/"+itoa(u.ID), map[string]bool{"disabled": true}, nil); code != 200 {
		t.Fatalf("disable viewer = %d", code)
	}
	if code := e.call(t, viewer, "GET", "/api/v1/auth/me", nil, nil); code != 401 {
		t.Fatalf("disabled viewer still signed in = %d", code)
	}

	// logout clears the session
	if code := e.call(t, admin, "POST", "/api/v1/auth/logout", nil, nil); code != 204 {
		t.Fatalf("logout = %d", code)
	}
	if code := e.call(t, admin, "GET", "/api/v1/containers", nil, nil); code != 401 {
		t.Fatalf("after logout = %d", code)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
