package setup

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/kidyoh/tailbee/internal/auth"
	"github.com/kidyoh/tailbee/internal/storage/sqlite"
)

type recorder struct {
	mu    sync.Mutex
	calls []string
}

func (r *recorder) Run(_ context.Context, name string, args ...string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, name+" "+strings.Join(args, " "))
	return "", nil
}

func fakeBinary(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "tailbee")
	if err := os.WriteFile(p, []byte("#!/bin/sh\necho tailbee\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func checkAdmin(t *testing.T, dataDir, user, password string) {
	t.Helper()
	store, err := sqlite.Open(dataDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	u, err := store.UserByName(context.Background(), user)
	if err != nil || u.Role != "admin" || u.Disabled || !auth.CheckPassword(u.PasswordHash, password) {
		t.Fatalf("admin %q not usable: %+v %v", user, u, err)
	}
}

func TestInstallHubWithSystemd(t *testing.T) {
	root := t.TempDir()
	r := &recorder{}
	res, err := InstallHub(context.Background(), Hub{Runtime: RuntimeSystemd, Paths: Paths{Root: root}, Binary: fakeBinary(t),
		AdminUser: "ops", AdminPassword: "correct horse battery", Env: map[string]string{"TAILBEE_DOMAIN": "logs.example.com", "TAILBEE_ACME_EMAIL": "me@example.com"}}, r)
	if err != nil {
		t.Fatal(err)
	}
	checkAdmin(t, filepath.Join(root, "var/lib/tailbee"), "ops", "correct horse battery")
	env, _ := os.ReadFile(filepath.Join(root, "etc/tailbee/tailbee.env"))
	for _, want := range []string{"TAILBEE_DOMAIN=logs.example.com", "TAILBEE_DATA_DIR=/var/lib/tailbee", "TAILBEE_ACME_EMAIL=me@example.com"} {
		if !strings.Contains(string(env), want) {
			t.Errorf("env file lacks %q:\n%s", want, env)
		}
	}
	if strings.Contains(string(env), "battery") {
		t.Error("the admin password ended up in the env file")
	}
	if st, _ := os.Stat(filepath.Join(root, "etc/tailbee/tailbee.env")); st.Mode().Perm() != 0o600 {
		t.Errorf("env file mode %v", st.Mode().Perm())
	}
	unit, _ := os.ReadFile(filepath.Join(root, "etc/systemd/system/tailbee.service"))
	if !strings.Contains(string(unit), "ExecStart=/usr/local/bin/tailbee serve") || !strings.Contains(string(unit), "ProtectSystem=strict") {
		t.Errorf("unit:\n%s", unit)
	}
	if _, err := os.Stat(filepath.Join(root, "usr/local/bin/tailbee")); err != nil {
		t.Error("binary not installed")
	}
	if got := strings.Join(r.calls, "; "); got != "systemctl daemon-reload; systemctl enable tailbee; systemctl restart tailbee" {
		t.Errorf("commands: %s", got)
	}
	if len(res.Files) < 3 {
		t.Errorf("files: %v", res.Files)
	}

	// Running setup again resets the password instead of failing.
	if _, err := InstallHub(context.Background(), Hub{Runtime: RuntimeSystemd, Paths: Paths{Root: root}, Binary: fakeBinary(t),
		AdminUser: "ops", AdminPassword: "a different passphrase", Env: map[string]string{}}, r); err != nil {
		t.Fatal(err)
	}
	checkAdmin(t, filepath.Join(root, "var/lib/tailbee"), "ops", "a different passphrase")
}

func TestInstallHubWithDocker(t *testing.T) {
	root := t.TempDir()
	r := &recorder{}
	_, err := InstallHub(context.Background(), Hub{Runtime: RuntimeDocker, Paths: Paths{Root: root}, Image: "ghcr.io/kidyoh/tailbee:1.2.3",
		AdminUser: "admin", AdminPassword: "long enough password", Env: map[string]string{"TAILBEE_RETENTION": "14d"}, Ports: []string{"443:443", "80:80"}}, r)
	if err != nil {
		t.Fatal(err)
	}
	checkAdmin(t, filepath.Join(root, "opt/tailbee/data"), "admin", "long enough password")
	c, _ := os.ReadFile(filepath.Join(root, "opt/tailbee/docker-compose.yml"))
	for _, want := range []string{"image: ghcr.io/kidyoh/tailbee:1.2.3", `- "443:443"`, "./data:/data", "env_file: tailbee.env", "/var/run/docker.sock:/var/run/docker.sock:ro"} {
		if !strings.Contains(string(c), want) {
			t.Errorf("compose lacks %q:\n%s", want, c)
		}
	}
	if len(r.calls) != 1 || !strings.HasPrefix(r.calls[0], "docker compose -f ") || !strings.HasSuffix(r.calls[0], " up -d") {
		t.Errorf("commands: %v", r.calls)
	}
}

func TestInstallAgent(t *testing.T) {
	r := &recorder{}
	res, err := InstallAgent(context.Background(), Agent{Runtime: RuntimeDocker, Image: "img", Env: map[string]string{"TAILBEE_HUB": "https://hub", "TAILBEE_JOIN_TOKEN": "tbee_join_abcdefghijklmnopqrstuvwxyz"}}, r)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 2 || !strings.Contains(r.calls[1], "-e TAILBEE_JOIN_TOKEN=tbee_join_abcdefghijklmnopqrstuvwxyz") || !strings.HasSuffix(r.calls[1], "img agent") {
		t.Fatalf("calls: %v", r.calls)
	}
	if strings.Contains(strings.Join(res.Commands, " "), "qrstuvwxyz") {
		t.Fatal("join token printed in the summary")
	}

	root := t.TempDir()
	r2 := &recorder{}
	if _, err := InstallAgent(context.Background(), Agent{Runtime: RuntimeSystemd, Paths: Paths{Root: root}, Binary: fakeBinary(t),
		Env: map[string]string{"TAILBEE_HUB": "https://hub", "TAILBEE_JOIN_TOKEN": "tok", "TAILBEE_AGENT_NAME": "web 2"}}, r2); err != nil {
		t.Fatal(err)
	}
	env, _ := os.ReadFile(filepath.Join(root, "etc/tailbee/agent.env"))
	if !strings.Contains(string(env), `TAILBEE_AGENT_NAME="web 2"`) || !strings.Contains(string(env), "TAILBEE_AGENT_STATE=/var/lib/tailbee-agent/state.json") {
		t.Fatalf("agent env:\n%s", env)
	}
	unit, _ := os.ReadFile(filepath.Join(root, "etc/systemd/system/tailbee-agent.service"))
	if !strings.Contains(string(unit), "ExecStart=/usr/local/bin/tailbee agent") {
		t.Fatalf("unit:\n%s", unit)
	}
}

func TestCloudflareCreatesThenFixesTheRecord(t *testing.T) {
	var mu sync.Mutex
	records := map[string]map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer good" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"success":false,"errors":[{"message":"Invalid API Token"}]}`)
			return
		}
		ok := func(v any) { _ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": v}) }
		switch {
		case r.Method == "GET" && r.URL.Path == "/zones":
			if r.URL.Query().Get("name") == "example.com" {
				ok([]map[string]string{{"id": "z1", "name": "example.com"}})
			} else {
				ok([]any{})
			}
		case r.Method == "GET" && r.URL.Path == "/zones/z1/dns_records":
			var out []map[string]any
			for id, rec := range records {
				if rec["name"] == r.URL.Query().Get("name") {
					out = append(out, map[string]any{"id": id, "content": rec["content"], "proxied": rec["proxied"]})
				}
			}
			ok(out)
		case r.Method == "POST" && r.URL.Path == "/zones/z1/dns_records":
			var rec map[string]any
			_ = json.NewDecoder(r.Body).Decode(&rec)
			records["r1"] = rec
			ok(rec)
		case r.Method == "PUT" && r.URL.Path == "/zones/z1/dns_records/r1":
			var rec map[string]any
			_ = json.NewDecoder(r.Body).Decode(&rec)
			records["r1"] = rec
			ok(rec)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	cf := &Cloudflare{Token: "good", BaseURL: srv.URL}
	msg, err := cf.EnsureA(ctx, "logs.example.com", "203.0.113.7")
	if err != nil || !strings.Contains(msg, "created") {
		t.Fatalf("create: %q %v", msg, err)
	}
	if msg, err := cf.EnsureA(ctx, "logs.example.com", "203.0.113.7"); err != nil || msg != "" {
		t.Fatalf("unchanged record reported %q %v", msg, err)
	}
	if msg, err := cf.EnsureA(ctx, "logs.example.com", "198.51.100.9"); err != nil || !strings.Contains(msg, "203.0.113.7 → 198.51.100.9") {
		t.Fatalf("update: %q %v", msg, err)
	}
	if records["r1"]["proxied"] != false {
		t.Fatal("record proxied by default")
	}
	if _, err := (&Cloudflare{Token: "bad", BaseURL: srv.URL}).EnsureA(ctx, "logs.example.com", "1.2.3.4"); err == nil || !strings.Contains(err.Error(), "Invalid API Token") {
		t.Fatalf("bad token: %v", err)
	}
	if _, err := cf.EnsureA(ctx, "logs.other.org", "1.2.3.4"); err == nil || !strings.Contains(err.Error(), "no Cloudflare zone") {
		t.Fatalf("unknown zone: %v", err)
	}
}

func TestPublicIPFallsBack(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }))
	defer bad.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "203.0.113.7\n") }))
	defer good.Close()
	old := PublicIPServices
	PublicIPServices = []string{bad.URL, good.URL}
	defer func() { PublicIPServices = old }()
	ip, err := PublicIP(context.Background(), nil)
	if err != nil || ip != "203.0.113.7" {
		t.Fatalf("%q %v", ip, err)
	}
}
