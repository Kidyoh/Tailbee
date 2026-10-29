/** Every setting Koozle reads (internal/config/config.go), for the configuration reference. */
export interface Setting {
  env: string;
  yaml?: string;
  default: string;
  group: "Server" | "Docker" | "Storage" | "Demo" | "Authentication" | "Secrets" | "Diagnostics";
  description: string;
  type: "string" | "bool" | "duration" | "size" | "int" | "list";
}

export const SETTINGS: Setting[] = [
  { env: "KOOZLE_CONFIG", default: "./config.yaml", group: "Server", type: "string", description: "Path to a YAML config file. Environment variables override values from the file; a missing file is fine unless this is set explicitly." },
  { env: "KOOZLE_ADDR", yaml: "addr", default: ":7070", group: "Server", type: "string", description: "Address and port to listen on." },
  { env: "KOOZLE_PUBLIC_URL", yaml: "public_url", default: "the listen address", group: "Server", type: "string", description: "Public base URL, used for links in alert notifications. Set it when Koozle sits behind a reverse proxy." },
  { env: "KOOZLE_LOG_LEVEL", yaml: "log_level", default: "info", group: "Diagnostics", type: "string", description: "Koozle's own log level: debug, info, warn or error." },
  { env: "KOOZLE_LOG_FORMAT", yaml: "log_format", default: "text", group: "Diagnostics", type: "string", description: "Koozle's own log format: text, or json for structured logs." },
  { env: "KOOZLE_PPROF", default: "unset", group: "Diagnostics", type: "bool", description: "Set to 1 to expose Go's profiler at /debug/pprof. Only for debugging." },
  { env: "KOOZLE_DOCKER", yaml: "docker.enabled", default: "true", group: "Docker", type: "bool", description: "Discover and tail containers through the Docker API." },
  { env: "KOOZLE_DOCKER_HOST", yaml: "docker.host", default: "DOCKER_HOST, or the local socket", group: "Docker", type: "string", description: "Docker daemon endpoint, e.g. unix:///var/run/docker.sock or tcp://socket-proxy:2375." },
  { env: "KOOZLE_DOCKER_BACKFILL", yaml: "docker.backfill", default: "500", group: "Docker", type: "int", description: "Lines read from a container's existing log the first time Koozle sees it. After that it resumes from its checkpoint." },
  { env: "KOOZLE_DOCKER_IGNORE_LABEL", yaml: "docker.ignore_label", default: "koozle.ignore", group: "Docker", type: "string", description: "Containers carrying this label are not tailed, unless its value is \"false\". Koozle always skips its own container." },
  { env: "KOOZLE_DATA_DIR", yaml: "data_dir", default: "./data (/data in the image)", group: "Storage", type: "string", description: "Where logs, the metadata database and secret.key are stored." },
  { env: "KOOZLE_RETENTION", yaml: "retention.max_age", default: "7d", group: "Storage", type: "duration", description: "Maximum age of stored lines. Whole days are dropped once they are older." },
  { env: "KOOZLE_RETENTION_SIZE", yaml: "retention.max_size", default: "5GB", group: "Storage", type: "size", description: "Maximum disk usage. When it is exceeded, the oldest days are dropped first." },
  { env: "KOOZLE_DEMO", yaml: "demo.enabled", default: "false", group: "Demo", type: "bool", description: "Start demo mode: a simulated five-service shop with a scripted incident every period." },
  { env: "KOOZLE_DEMO_PERIOD", yaml: "demo.period", default: "10m", group: "Demo", type: "duration", description: "Length of one demo incident cycle." },
  { env: "KOOZLE_DEMO_BACKFILL", yaml: "demo.backfill", default: "1h", group: "Demo", type: "duration", description: "History generated when demo mode starts, so charts have data immediately." },
  { env: "KOOZLE_SANDBOX", yaml: "sandbox.enabled", default: "false", group: "Demo", type: "bool", description: "Run as a public demo: a shared admin account shown on the sign-in page, alert deliveries switched off, account changes refused, and visitors' changes reset on a schedule. Use with KOOZLE_DEMO=true and KOOZLE_DOCKER=false." },
  { env: "KOOZLE_SANDBOX_USER", yaml: "sandbox.user", default: "demo", group: "Demo", type: "string", description: "Sandbox: the shared account's username." },
  { env: "KOOZLE_SANDBOX_PASSWORD", yaml: "sandbox.password", default: "koozle-demo", group: "Demo", type: "string", description: "Sandbox: the shared account's password, shown on the sign-in page." },
  { env: "KOOZLE_SANDBOX_RESET", yaml: "sandbox.reset", default: "24h", group: "Demo", type: "duration", description: "Sandbox: how often rules, channels, saved searches, tokens and extra users made by visitors are wiped and the sample content restored." },
  { env: "KOOZLE_AUTH", yaml: "auth.mode", default: "local", group: "Authentication", type: "string", description: "local (accounts stored in Koozle), proxy (trust a reverse proxy's user header) or none (no sign-in)." },
  { env: "KOOZLE_ADMIN_USER", yaml: "auth.admin_user", default: "admin", group: "Authentication", type: "string", description: "Username for the admin created at startup with KOOZLE_ADMIN_PASSWORD." },
  { env: "KOOZLE_ADMIN_PASSWORD", yaml: "auth.admin_password", default: "unset", group: "Authentication", type: "string", description: "Create this admin on first start and skip the setup page. At least 10 characters." },
  { env: "KOOZLE_SETUP_CODE", default: "random", group: "Authentication", type: "string", description: "Fix the one-time setup code instead of generating one (useful for automation and tests)." },
  { env: "KOOZLE_SESSION_TTL", yaml: "auth.session_ttl", default: "30d", group: "Authentication", type: "duration", description: "How long a browser session lasts. It is extended while in use." },
  { env: "KOOZLE_SECURE_COOKIE", default: "false", group: "Authentication", type: "bool", description: "Always mark the session cookie Secure. It already is for HTTPS requests, including through a trusted proxy." },
  { env: "KOOZLE_METRICS_PUBLIC", yaml: "auth.metrics_public", default: "false", group: "Authentication", type: "bool", description: "Serve /metrics without an API token." },
  { env: "KOOZLE_TRUSTED_PROXIES", yaml: "auth.trusted_proxies", default: "127.0.0.1,::1", group: "Authentication", type: "list", description: "Addresses or CIDRs allowed to set X-Forwarded-For / X-Forwarded-Proto, and the proxy user header in proxy mode." },
  { env: "KOOZLE_AUTH_PROXY_HEADER", yaml: "auth.proxy.header", default: "Remote-User", group: "Authentication", type: "string", description: "Proxy mode: the header that carries the signed-in username." },
  { env: "KOOZLE_AUTH_PROXY_DEFAULT_ROLE", yaml: "auth.proxy.default_role", default: "viewer", group: "Authentication", type: "string", description: "Proxy mode: role for users seen for the first time (viewer or admin)." },
  { env: "KOOZLE_AUTH_PROXY_ADMINS", yaml: "auth.proxy.admins", default: "none", group: "Authentication", type: "list", description: "Proxy mode: comma-separated usernames that are always admins." },
  { env: "KOOZLE_SECRET_KEY", yaml: "secret_key", default: "generated secret.key", group: "Secrets", type: "string", description: "Key that encrypts alert channel credentials: base64 of 32 bytes, or any passphrase (hashed with SHA-256)." },
];
