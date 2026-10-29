package certs

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSelfSignedIsStableAndPinned(t *testing.T) {
	dir := t.TempDir()
	a, err := Setup(Options{SelfSigned: true, DataDir: dir}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	b, err := Setup(Options{SelfSigned: true, DataDir: dir}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	if a.Fingerprint == "" || a.Fingerprint != b.Fingerprint {
		t.Fatalf("fingerprint changed across restarts: %q vs %q", a.Fingerprint, b.Fingerprint)
	}
}

func TestRedirectKeepsPathAndQuery(t *testing.T) {
	rec := httptest.NewRecorder()
	Redirect().ServeHTTP(rec, httptest.NewRequest("GET", "http://logs.example.com:80/explore?q=level:error", nil))
	if rec.Code != http.StatusPermanentRedirect || rec.Header().Get("Location") != "https://logs.example.com/explore?q=level:error" {
		t.Fatalf("%d %q", rec.Code, rec.Header().Get("Location"))
	}
}
