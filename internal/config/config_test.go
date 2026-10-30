package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestDefaults(t *testing.T) {
	cfg, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != ":7070" || !cfg.Docker.Enabled || cfg.Demo.Enabled || time.Duration(cfg.Retention.MaxAge) != 7*24*time.Hour || cfg.Retention.MaxSize != 5<<30 {
		t.Fatalf("defaults = %+v", cfg)
	}
}

func TestYAMLAndEnvPrecedence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tailbee.yaml")
	os.WriteFile(path, []byte(`
addr: ":9000"
demo:
  enabled: true
  period: 2m
retention:
  max_age: 3d
  max_size: 512MB
  rules:
    - label: tier=debug
      max_age: 12h
`), 0o644)
	cfg, err := Load(env(map[string]string{"TAILBEE_CONFIG": path, "TAILBEE_ADDR": ":8080", "TAILBEE_DOCKER": "false"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != ":8080" || cfg.Docker.Enabled || !cfg.Demo.Enabled || time.Duration(cfg.Demo.Period) != 2*time.Minute {
		t.Fatalf("cfg = %+v", cfg)
	}
	if time.Duration(cfg.Retention.MaxAge) != 72*time.Hour || cfg.Retention.MaxSize != 512<<20 {
		t.Fatalf("retention = %+v", cfg.Retention)
	}
	if len(cfg.Retention.Rules) != 1 || time.Duration(cfg.Retention.Rules[0].MaxAge) != 12*time.Hour {
		t.Fatalf("rules = %+v", cfg.Retention.Rules)
	}
}

func TestInvalid(t *testing.T) {
	if _, err := Load(env(map[string]string{"TAILBEE_DEMO": "maybe"})); err == nil {
		t.Fatal("expected error for bad bool")
	}
	if _, err := Load(env(map[string]string{"TAILBEE_CONFIG": "/does/not/exist.yaml"})); err == nil {
		t.Fatal("expected error for missing explicit config")
	}
	if _, err := ParseBytes("12XB"); err == nil {
		t.Fatal("expected error for bad size")
	}
}

// The shipped example must stay loadable.
func TestExampleConfigLoads(t *testing.T) {
	env := map[string]string{"TAILBEE_CONFIG": "../../config.example.yaml"}
	cfg, err := Load(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Auth.Mode != "local" || len(cfg.Auth.TrustedProxies) != 2 || len(cfg.Retention.Rules) != 2 {
		t.Fatalf("example config = %+v", cfg.Auth)
	}
}

func TestAuthEnv(t *testing.T) {
	env := map[string]string{"TAILBEE_AUTH": "proxy", "TAILBEE_TRUSTED_PROXIES": "10.0.0.0/8, 172.16.0.0/12", "TAILBEE_AUTH_PROXY_ADMINS": "alice,bob", "TAILBEE_SESSION_TTL": "12h"}
	cfg, err := Load(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Auth.Mode != "proxy" || len(cfg.Auth.TrustedProxies) != 2 || cfg.Auth.TrustedProxies[1] != "172.16.0.0/12" || len(cfg.Auth.Proxy.Admins) != 2 || time.Duration(cfg.Auth.SessionTTL) != 12*time.Hour {
		t.Fatalf("auth = %+v", cfg.Auth)
	}
	env = map[string]string{"TAILBEE_AUTH": "open"}
	if _, err := Load(func(k string) string { return env[k] }); err == nil {
		t.Fatal("invalid mode accepted")
	}
}
