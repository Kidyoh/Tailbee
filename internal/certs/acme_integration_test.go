//go:build integration

// Automatic HTTPS against Pebble, Let's Encrypt's test CA:
//
//	go install github.com/letsencrypt/pebble/v2/cmd/pebble@v2.8.0
//	go test -tags integration -run ACME ./internal/certs/
package certs

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, p, _ := net.SplitHostPort(l.Addr().String())
	return p
}

func TestACMEIssuesAndServesACertificate(t *testing.T) {
	bin, err := exec.LookPath("pebble")
	if err != nil {
		if gp := os.Getenv("GOPATH"); gp != "" {
			bin = filepath.Join(gp, "bin", "pebble")
		} else if home, _ := os.UserHomeDir(); home != "" {
			bin = filepath.Join(home, "go", "bin", "pebble")
		}
		if _, err := os.Stat(bin); err != nil {
			t.Skip("pebble not installed")
		}
	}
	dir := t.TempDir()
	// Pebble's own HTTPS certificate: reuse our self-signed generator.
	pcert, pkey := filepath.Join(dir, "pebble.crt"), filepath.Join(dir, "pebble.key")
	if err := generate(pcert, pkey, "localhost"); err != nil {
		t.Fatal(err)
	}
	api, mgmt := freePort(t), freePort(t)
	cfg := map[string]any{"pebble": map[string]any{
		"listenAddress": "127.0.0.1:" + api, "managementListenAddress": "127.0.0.1:" + mgmt,
		"certificate": pcert, "privateKey": pkey, "httpPort": 5002, "tlsPort": 5001,
	}}
	b, _ := json.Marshal(cfg)
	cfgPath := filepath.Join(dir, "pebble.json")
	_ = os.WriteFile(cfgPath, b, 0o644)
	cmd := exec.Command(bin, "-config", cfgPath, "-strict=false")
	// Skip challenge validation: there is no public DNS here. Everything else (accounts,
	// orders, CSR, issuance, the certificate chain) is real.
	cmd.Env = append(os.Environ(), "PEBBLE_VA_ALWAYS_VALID=1", "PEBBLE_WFE_NONCEREJECT=0")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })

	// Wait for Pebble.
	trust := x509.NewCertPool()
	pb, _ := os.ReadFile(pcert)
	trust.AppendCertsFromPEM(pb)
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: trust}}, Timeout: 5 * time.Second}
	deadline := time.Now().Add(20 * time.Second)
	for {
		res, err := client.Get("https://localhost:" + api + "/dir")
		if err == nil {
			res.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("pebble did not start: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}

	srv, err := Setup(Options{Domain: "logs.tailbee.test", Email: "ops@tailbee.test", DataDir: filepath.Join(dir, "data"),
		Directory: "https://localhost:" + api + "/dir", CAFile: pcert}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	leaf, err := srv.Obtain(ctx, "logs.tailbee.test")
	if err != nil {
		t.Fatalf("obtain: %v", err)
	}
	if len(leaf.DNSNames) != 1 || leaf.DNSNames[0] != "logs.tailbee.test" || !strings.Contains(leaf.Issuer.CommonName, "Pebble") {
		t.Fatalf("unexpected certificate: names %v issuer %q", leaf.DNSNames, leaf.Issuer.CommonName)
	}

	// Serve with it and connect as a browser would, trusting Pebble's root.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	hs := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }), TLSConfig: srv.TLS}
	go func() { _ = hs.ServeTLS(ln, "", "") }()
	defer hs.Close()
	res, err := client.Get("https://localhost:" + mgmt + "/roots/0")
	if err != nil {
		t.Fatal(err)
	}
	rootPEM, _ := io.ReadAll(res.Body)
	res.Body.Close()
	roots := x509.NewCertPool()
	if blk, _ := pem.Decode(rootPEM); blk == nil || !roots.AppendCertsFromPEM(rootPEM) {
		t.Fatal("no Pebble root")
	}
	// Pebble issues through an intermediate; trust its chain from the root.
	browser := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: "logs.tailbee.test"},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, ln.Addr().String())
		},
	}, Timeout: 5 * time.Second}
	got, err := browser.Get("https://logs.tailbee.test/healthz")
	if err != nil {
		t.Fatalf("HTTPS with the issued certificate: %v", err)
	}
	body, _ := io.ReadAll(got.Body)
	got.Body.Close()
	if string(body) != "ok" {
		t.Fatalf("body %q", body)
	}

	// A restart reuses the cached certificate instead of asking the CA again.
	again, err := Setup(Options{Domain: "logs.tailbee.test", DataDir: filepath.Join(dir, "data"), Directory: "https://127.0.0.1:1/dir"}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	if c, err := again.Obtain(ctx, "logs.tailbee.test"); err != nil || c.SerialNumber.Cmp(leaf.SerialNumber) != 0 {
		t.Fatalf("cached certificate not reused: %v", err)
	}
}
