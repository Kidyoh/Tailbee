// Package config loads settings from defaults, an optional YAML file and environment
// variables (highest precedence). Every setting has a working default.
package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/kidyoh/tailbee/internal/storage/query"
)

// Duration accepts Go durations plus d/w units ("7d").
type Duration time.Duration

func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	v, err := query.ParseDuration(n.Value)
	if err != nil {
		return err
	}
	*d = Duration(v)
	return nil
}

func (d Duration) MarshalYAML() (any, error) { return time.Duration(d).String(), nil }

// Bytes accepts sizes like "512MB", "5GB" or a plain byte count.
type Bytes int64

func (b *Bytes) UnmarshalYAML(n *yaml.Node) error {
	v, err := ParseBytes(n.Value)
	if err != nil {
		return err
	}
	*b = Bytes(v)
	return nil
}

// ParseBytes parses a human size. Units are powers of 1024; "0" disables the limit.
func ParseBytes(s string) (int64, error) {
	s = strings.TrimSpace(strings.ToUpper(s))
	mult := int64(1)
	for _, u := range []struct {
		suffix string
		mult   int64
	}{{"TB", 1 << 40}, {"GB", 1 << 30}, {"MB", 1 << 20}, {"KB", 1 << 10}, {"T", 1 << 40}, {"G", 1 << 30}, {"M", 1 << 20}, {"K", 1 << 10}, {"B", 1}} {
		if strings.HasSuffix(s, u.suffix) {
			s, mult = strings.TrimSpace(strings.TrimSuffix(s, u.suffix)), u.mult
			break
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 {
		return 0, fmt.Errorf("invalid size %q", s)
	}
	return int64(f * float64(mult)), nil
}

type RetentionRule struct {
	Container string   `yaml:"container"`
	Label     string   `yaml:"label"`
	MaxAge    Duration `yaml:"max_age"`
}

type Retention struct {
	MaxAge  Duration        `yaml:"max_age"`
	MaxSize Bytes           `yaml:"max_size"`
	Rules   []RetentionRule `yaml:"rules"`
}

type Docker struct {
	Enabled     bool   `yaml:"enabled"`
	Host        string `yaml:"host"`
	Backfill    int    `yaml:"backfill"`
	IgnoreLabel string `yaml:"ignore_label"`
	// Stats samples each running container's CPU, memory, network and disk use.
	Stats bool `yaml:"stats"`
}

type Demo struct {
	Enabled  bool     `yaml:"enabled"`
	Period   Duration `yaml:"period"`
	Backfill Duration `yaml:"backfill"`
}

// TLS gives the hub HTTPS on its own (see internal/certs).
type TLS struct {
	Domain     string `yaml:"domain"`      // public name: automatic certificates (Let's Encrypt)
	Email      string `yaml:"email"`       // contact for the CA; optional
	CertFile   string `yaml:"cert_file"`   // or bring your own certificate
	KeyFile    string `yaml:"key_file"`    //
	SelfSigned bool   `yaml:"self_signed"` // or a self-signed certificate (LAN; agents pin it)
	HTTPAddr   string `yaml:"http_addr"`   // plain-HTTP listener for ACME challenges and redirects (default :80)
	Directory  string `yaml:"acme_directory"`
	CAFile     string `yaml:"acme_ca_file"`
}

// Vercel follows Vercel projects' runtime logs through Vercel's API (see internal/vercel).
type Vercel struct {
	Token    string   `yaml:"token"`    // an access token (vercel.com/account/tokens); empty: off
	Team     string   `yaml:"team"`     // team ID or slug, for projects owned by a team
	Projects []string `yaml:"projects"` // project names or IDs; empty: every project the token sees
	APIURL   string   `yaml:"api_url"`  // default https://api.vercel.com (a proxy, or tests)
}

// Sandbox runs Tailbee as a public demo (see internal/sandbox).
type Sandbox struct {
	Enabled  bool     `yaml:"enabled"`
	User     string   `yaml:"user"`
	Password string   `yaml:"password"`
	Reset    Duration `yaml:"reset"` // how often visitors' changes are wiped
}

type AuthProxy struct {
	Header      string   `yaml:"header"`
	DefaultRole string   `yaml:"default_role"`
	Admins      []string `yaml:"admins"`
}

type Auth struct {
	Mode          string   `yaml:"mode"` // local | proxy | none
	SessionTTL    Duration `yaml:"session_ttl"`
	AdminUser     string   `yaml:"admin_user"`
	AdminPassword string   `yaml:"admin_password"`
	SetupCode     string   `yaml:"setup_code"`
	MetricsPublic bool     `yaml:"metrics_public"`
	SecureCookie  bool     `yaml:"secure_cookie"`
	// TrustedProxies may set X-Forwarded-For/-Proto (and the user header in proxy mode).
	TrustedProxies []string  `yaml:"trusted_proxies"`
	Proxy          AuthProxy `yaml:"proxy"`
}

type Config struct {
	Addr      string    `yaml:"addr"`
	PublicURL string    `yaml:"public_url"` // used for links in alerts
	DataDir   string    `yaml:"data_dir"`
	LogLevel  string    `yaml:"log_level"`
	LogFormat string    `yaml:"log_format"`
	Docker    Docker    `yaml:"docker"`
	Demo      Demo      `yaml:"demo"`
	Retention Retention `yaml:"retention"`
	Auth      Auth      `yaml:"auth"`
	Sandbox   Sandbox   `yaml:"sandbox"`
	TLS       TLS       `yaml:"tls"`
	Vercel    Vercel    `yaml:"vercel"`
	// Files are log files to follow (paths or globs); PM2 follows this user's PM2 apps.
	Files []string `yaml:"files"`
	PM2   bool     `yaml:"pm2"`
	// AgentUpdates offers agents installed as binaries the hub's own build, so they follow
	// the hub's version.
	AgentUpdates bool `yaml:"agent_updates"`
	// SecretKey encrypts alert channel credentials at rest; when empty a key file is
	// generated in the data directory.
	SecretKey string `yaml:"secret_key"`
}

// Default returns the zero-config settings.
func Default() Config {
	return Config{
		Addr:         ":7070",
		DataDir:      "./data",
		LogLevel:     "info",
		LogFormat:    "text",
		Docker:       Docker{Enabled: true, Backfill: 500, IgnoreLabel: "tailbee.ignore", Stats: true},
		AgentUpdates: true,
		Demo:         Demo{Period: Duration(10 * time.Minute), Backfill: Duration(time.Hour)},
		Retention:    Retention{MaxAge: Duration(7 * 24 * time.Hour), MaxSize: Bytes(5 << 30)},
		Auth:         Auth{Mode: "local", SessionTTL: Duration(30 * 24 * time.Hour), AdminUser: "admin", TrustedProxies: []string{"127.0.0.1/32", "::1/128"}},
		Sandbox:      Sandbox{User: "demo", Password: "tailbee-demo", Reset: Duration(24 * time.Hour)},
	}
}

// Load builds the configuration. The YAML file is read from TAILBEE_CONFIG, or ./config.yaml
// if present.
func Load(getenv func(string) string) (Config, error) {
	cfg := Default()
	path := getenv("TAILBEE_CONFIG")
	explicit := path != ""
	if !explicit {
		path = "config.yaml"
	}
	if b, err := os.ReadFile(path); err == nil {
		if err := yaml.Unmarshal(b, &cfg); err != nil {
			return cfg, fmt.Errorf("%s: %w", path, err)
		}
	} else if explicit {
		return cfg, fmt.Errorf("read config: %w", err)
	}
	return cfg, applyEnv(&cfg, getenv)
}

func applyEnv(cfg *Config, getenv func(string) string) error {
	var errs []string
	str := func(key string, dst *string) {
		if v := getenv(key); v != "" {
			*dst = v
		}
	}
	boolean := func(key string, dst *bool) {
		if v := getenv(key); v != "" {
			b, err := strconv.ParseBool(v)
			if err != nil {
				errs = append(errs, fmt.Sprintf("%s: %v", key, err))
				return
			}
			*dst = b
		}
	}
	dur := func(key string, dst *Duration) {
		if v := getenv(key); v != "" {
			d, err := query.ParseDuration(v)
			if err != nil {
				errs = append(errs, fmt.Sprintf("%s: %v", key, err))
				return
			}
			*dst = Duration(d)
		}
	}
	str("TAILBEE_ADDR", &cfg.Addr)
	str("TAILBEE_PUBLIC_URL", &cfg.PublicURL)
	str("TAILBEE_DATA_DIR", &cfg.DataDir)
	str("TAILBEE_LOG_LEVEL", &cfg.LogLevel)
	str("TAILBEE_LOG_FORMAT", &cfg.LogFormat)
	boolean("TAILBEE_DOCKER", &cfg.Docker.Enabled)
	str("TAILBEE_DOCKER_HOST", &cfg.Docker.Host)
	str("TAILBEE_DOCKER_IGNORE_LABEL", &cfg.Docker.IgnoreLabel)
	boolean("TAILBEE_DOCKER_STATS", &cfg.Docker.Stats)
	if v := getenv("TAILBEE_DOCKER_BACKFILL"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			errs = append(errs, fmt.Sprintf("TAILBEE_DOCKER_BACKFILL: %v", err))
		}
		cfg.Docker.Backfill = n
	}
	boolean("TAILBEE_DEMO", &cfg.Demo.Enabled)
	dur("TAILBEE_DEMO_PERIOD", &cfg.Demo.Period)
	dur("TAILBEE_DEMO_BACKFILL", &cfg.Demo.Backfill)
	dur("TAILBEE_RETENTION", &cfg.Retention.MaxAge)
	if v := getenv("TAILBEE_RETENTION_SIZE"); v != "" {
		n, err := ParseBytes(v)
		if err != nil {
			errs = append(errs, fmt.Sprintf("TAILBEE_RETENTION_SIZE: %v", err))
		}
		cfg.Retention.MaxSize = Bytes(n)
	}
	list := func(key string, dst *[]string) {
		if v := getenv(key); v != "" {
			*dst = nil
			for _, x := range strings.Split(v, ",") {
				if x = strings.TrimSpace(x); x != "" {
					*dst = append(*dst, x)
				}
			}
		}
	}
	str("TAILBEE_AUTH", &cfg.Auth.Mode)
	dur("TAILBEE_SESSION_TTL", &cfg.Auth.SessionTTL)
	str("TAILBEE_ADMIN_USER", &cfg.Auth.AdminUser)
	str("TAILBEE_ADMIN_PASSWORD", &cfg.Auth.AdminPassword)
	str("TAILBEE_SETUP_CODE", &cfg.Auth.SetupCode)
	boolean("TAILBEE_METRICS_PUBLIC", &cfg.Auth.MetricsPublic)
	boolean("TAILBEE_SECURE_COOKIE", &cfg.Auth.SecureCookie)
	list("TAILBEE_TRUSTED_PROXIES", &cfg.Auth.TrustedProxies)
	str("TAILBEE_AUTH_PROXY_HEADER", &cfg.Auth.Proxy.Header)
	str("TAILBEE_AUTH_PROXY_DEFAULT_ROLE", &cfg.Auth.Proxy.DefaultRole)
	list("TAILBEE_AUTH_PROXY_ADMINS", &cfg.Auth.Proxy.Admins)
	str("TAILBEE_SECRET_KEY", &cfg.SecretKey)
	str("TAILBEE_DOMAIN", &cfg.TLS.Domain)
	str("TAILBEE_ACME_EMAIL", &cfg.TLS.Email)
	str("TAILBEE_TLS_CERT", &cfg.TLS.CertFile)
	str("TAILBEE_TLS_KEY", &cfg.TLS.KeyFile)
	boolean("TAILBEE_TLS_SELF_SIGNED", &cfg.TLS.SelfSigned)
	str("TAILBEE_HTTP_ADDR", &cfg.TLS.HTTPAddr)
	str("TAILBEE_ACME_DIRECTORY", &cfg.TLS.Directory)
	str("TAILBEE_ACME_CA", &cfg.TLS.CAFile)
	boolean("TAILBEE_SANDBOX", &cfg.Sandbox.Enabled)
	list("TAILBEE_FILES", &cfg.Files)
	boolean("TAILBEE_PM2", &cfg.PM2)
	boolean("TAILBEE_AGENT_UPDATES", &cfg.AgentUpdates)
	str("TAILBEE_VERCEL_TOKEN", &cfg.Vercel.Token)
	str("TAILBEE_VERCEL_TEAM", &cfg.Vercel.Team)
	list("TAILBEE_VERCEL_PROJECTS", &cfg.Vercel.Projects)
	str("TAILBEE_VERCEL_API_URL", &cfg.Vercel.APIURL)
	str("TAILBEE_SANDBOX_USER", &cfg.Sandbox.User)
	str("TAILBEE_SANDBOX_PASSWORD", &cfg.Sandbox.Password)
	dur("TAILBEE_SANDBOX_RESET", &cfg.Sandbox.Reset)
	if cfg.TLS.Domain != "" || cfg.TLS.CertFile != "" || cfg.TLS.SelfSigned {
		// HTTPS on its own: the standard port unless one was chosen, and links that use it.
		if getenv("TAILBEE_ADDR") == "" && cfg.Addr == ":7070" && cfg.TLS.Domain != "" {
			cfg.Addr = ":443"
		}
		if cfg.TLS.HTTPAddr == "" && cfg.TLS.Domain != "" {
			cfg.TLS.HTTPAddr = ":80"
		}
		if cfg.PublicURL == "" && cfg.TLS.Domain != "" {
			cfg.PublicURL = "https://" + cfg.TLS.Domain
			if _, port, err := net.SplitHostPort(cfg.Addr); err == nil && port != "443" {
				cfg.PublicURL += ":" + port
			}
		}
	}
	if cfg.Sandbox.Enabled && cfg.Auth.Mode != "local" {
		errs = append(errs, "TAILBEE_SANDBOX: needs TAILBEE_AUTH=local (the sandbox signs visitors in with a shared local account)")
	}
	switch cfg.Auth.Mode {
	case "local", "proxy", "none":
	default:
		errs = append(errs, fmt.Sprintf("TAILBEE_AUTH: must be local, proxy or none (got %q)", cfg.Auth.Mode))
	}
	if len(errs) > 0 {
		return fmt.Errorf("invalid environment: %s", strings.Join(errs, "; "))
	}
	return nil
}
