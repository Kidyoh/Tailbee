package fleet

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// fakeBuild writes an executable standing in for the hub's build: it answers "version".
func fakeBuild(t *testing.T, version string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "tailbee")
	if err := os.WriteFile(p, []byte("#!/bin/sh\necho tailbee "+version+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func get(t *testing.T, url, auth string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	if auth != "" {
		req.Header.Set("Authorization", "Bearer "+auth)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}

func TestJoinScriptAndDownload(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the install script offers Linux builds")
	}
	e := newEnv(t)
	build := fakeBuild(t, "9.9.9")
	e.hub.Dist = &Dist{Self: build, Version: "9.9.9"}
	e.hub.PublicURL = "https://logs.example.com"
	e.hub.Fingerprint, e.hub.Pin = "sha256:ab", "sha256//pin="
	mux := http.NewServeMux()
	mux.Handle("/api/v1/agent/", e.hub.Handler())
	mux.HandleFunc("GET /join/{token}", e.hub.Join)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	ctx := context.Background()
	tok, _, err := e.hub.CreateJoinToken(ctx, "", 1, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	_, script := get(t, srv.URL+"/join/"+tok, "")
	sum, _ := FileSHA256(build)
	for _, want := range []string{"HUB='https://logs.example.com'", "TOKEN='" + tok + "'", "FINGERPRINT='sha256:ab'", "PIN='sha256//pin='",
		runtime.GOARCH + ") sum='" + sum + "'", "agent install --yes", "--pinnedpubkey"} {
		if !strings.Contains(script, want) {
			t.Errorf("script lacks %q", want)
		}
	}
	if _, alias := get(t, srv.URL+"/api/v1/agent/install.sh?token="+tok, ""); alias != script {
		t.Error("install.sh differs from /join")
	}
	if _, bad := get(t, srv.URL+"/join/tbee_join_nope", ""); !strings.Contains(bad, "unknown, used up or expired") || !strings.Contains(bad, "exit 1") {
		t.Errorf("bad token script: %s", bad)
	}

	dl := srv.URL + "/api/v1/agent/download?os=linux&arch=" + runtime.GOARCH
	if res, _ := get(t, dl, ""); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("anonymous download: %d", res.StatusCode)
	}
	res, body := get(t, dl, tok)
	if res.StatusCode != http.StatusOK || res.Header.Get("X-Tailbee-Sha256") != sum || !strings.Contains(body, "tailbee 9.9.9") {
		t.Errorf("download with a join token: %d %v", res.StatusCode, res.Header)
	}
	if res, _ := get(t, srv.URL+"/api/v1/agent/download?os=linux&arch=riscv64", tok); res.StatusCode != http.StatusNotFound {
		t.Errorf("unknown arch: %d", res.StatusCode)
	}
	// Downloading doesn't use the token up; joining does.
	if !e.hub.joinTokenValid(ctx, tok) {
		t.Error("the download used the token")
	}
}

func TestAgentUpdatesItselfToTheHubsBuild(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("needs a shell script as the fake build")
	}
	e := newEnv(t)
	build := fakeBuild(t, "2.0.0")
	e.hub.Dist = &Dist{Self: build, Version: "2.0.0"}
	e.hub.Updates = true
	if runtime.GOOS != "linux" {
		e.hub.Dist = &Dist{Dir: filepath.Dir(build)}
		_ = os.Rename(build, filepath.Join(filepath.Dir(build), "tailbee-"+runtime.GOOS+"-"+runtime.GOARCH))
	}
	tok, _, _ := e.hub.CreateJoinToken(context.Background(), "", -1, 0)
	dir := t.TempDir()
	a, err := NewAgent(AgentConfig{Hub: e.srv.URL, Token: tok, StateFile: filepath.Join(dir, "state.json"), Insecure: true, Version: "1.0.0",
		FlushEvery: 20 * time.Millisecond, Retry: 20 * time.Millisecond, UpdateDir: filepath.Join(dir, "bin")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := a.Enroll(ctx, "h", "m"); err != nil {
		t.Fatal(err)
	}
	err = a.Run(ctx)
	var up *UpdatedError
	if !errors.As(err, &up) || up.Version != "2.0.0" || up.Path != filepath.Join(dir, "bin", "tailbee") {
		t.Fatalf("Run: %v", err)
	}
	if got, _ := FileSHA256(up.Path); got != func() string { s, _ := e.hub.Dist.Find(runtime.GOOS, runtime.GOARCH); return s.SHA256 }() {
		t.Fatal("the installed update is not the hub's build")
	}
	if target, err := HandoffTarget(filepath.Join(dir, "bin")); err != nil || target != up.Path {
		t.Fatalf("handoff: %q %v", target, err)
	}

	// Off on the hub, or for an agent without an update directory: no offer.
	e.hub.Updates = false
	b, _ := NewAgent(AgentConfig{Hub: e.srv.URL, Token: tok, Insecure: true, Version: "1.0.0", UpdateDir: filepath.Join(t.TempDir(), "bin")}, nil)
	_ = b.Enroll(ctx, "h2", "m2")
	rctx, rcancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer rcancel()
	if err := b.Run(rctx); err != nil {
		t.Fatalf("with updates off: %v", err)
	}
}

func TestHandoffTargetSkipsItselfAndMissing(t *testing.T) {
	if _, err := HandoffTarget(""); !errors.Is(err, ErrNoHandoff) {
		t.Fatal("empty dir")
	}
	if _, err := HandoffTarget(t.TempDir()); !errors.Is(err, ErrNoHandoff) {
		t.Fatal("no build")
	}
}
