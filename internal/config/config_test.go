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
	path := filepath.Join(t.TempDir(), "koozle.yaml")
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
	cfg, err := Load(env(map[string]string{"KOOZLE_CONFIG": path, "KOOZLE_ADDR": ":8080", "KOOZLE_DOCKER": "false"}))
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
	if _, err := Load(env(map[string]string{"KOOZLE_DEMO": "maybe"})); err == nil {
		t.Fatal("expected error for bad bool")
	}
	if _, err := Load(env(map[string]string{"KOOZLE_CONFIG": "/does/not/exist.yaml"})); err == nil {
		t.Fatal("expected error for missing explicit config")
	}
	if _, err := ParseBytes("12XB"); err == nil {
		t.Fatal("expected error for bad size")
	}
}
