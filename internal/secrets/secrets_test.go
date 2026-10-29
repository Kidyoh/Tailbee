package secrets

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSealOpen(t *testing.T) {
	key, _, err := LoadKey(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := New(key)
	s, err := b.Seal([]byte(`{"webhook_url":"https://hooks.example/x"}`))
	if err != nil || !IsSealed(s) {
		t.Fatalf("seal = %q, %v", s, err)
	}
	s2, _ := b.Seal([]byte(`{"webhook_url":"https://hooks.example/x"}`))
	if s == s2 {
		t.Fatal("nonce reuse: identical ciphertexts")
	}
	pt, err := b.Open(s)
	if err != nil || string(pt) != `{"webhook_url":"https://hooks.example/x"}` {
		t.Fatalf("open = %q, %v", pt, err)
	}
	other, _ := New(ParseKey("another key entirely"))
	if _, err := other.Open(s); err == nil {
		t.Fatal("opened with the wrong key")
	}
	if _, err := b.Open("plain"); err == nil {
		t.Fatal("opened an unsealed value")
	}
}

func TestLoadKey(t *testing.T) {
	dir := t.TempDir()
	k1, src, err := LoadKey(dir, "")
	if err != nil || len(k1) != 32 || src != filepath.Join(dir, KeyFile) {
		t.Fatalf("first load: %v %q %v", len(k1), src, err)
	}
	if st, _ := os.Stat(filepath.Join(dir, KeyFile)); st.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode = %v", st.Mode().Perm())
	}
	k2, _, _ := LoadKey(dir, "")
	if string(k1) != string(k2) {
		t.Fatal("key changed between loads")
	}
	k3, src, _ := LoadKey(dir, "correct horse battery staple")
	if src != "TAILBEE_SECRET_KEY" || string(k3) == string(k1) || len(k3) != 32 {
		t.Fatal("env key not used")
	}
	if got := ParseKey("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="); len(got) != 32 || got[0] != 0 {
		t.Fatal("base64 key not decoded")
	}
}
