/** Every setting Tailbee reads (internal/config/config.go), for the configuration reference. */
export interface Setting {
  env: string;
  yaml?: string;
  default: string;
  group: "Server" | "HTTPS" | "Docker" | "Vercel" | "Storage" | "Demo" | "Authentication" | "Secrets" | "Diagnostics";
  description: string;
  type: "string" | "bool" | "duration" | "size" | "int" | "list";
}

export const SETTINGS: Setting[] = [
  { env: "TAILBEE_CONFIG", default: "./config.yaml", group: "Server", type: "string", description: "Path to a YAML config file. Environment variables override values from the file; a missing file is fine unless this is set explicitly." },
  { env: "TAILBEE_ADDR", yaml: "addr", default: ":7070", group: "Server", type: "string", description: "Address and port to listen on." },
  { env: "TAILBEE_PUBLIC_URL", yaml: "public_url", default: "the listen address", group: "Server", type: "string", description: "Public base URL, used for links in alert notifications. Set it when Tailbee sits behind a reverse proxy." },
  { env: "TAILBEE_AGENT_UPDATES", yaml: "agent_updates", default: "true", group: "Server", type: "bool", description: "Offer agents installed as binaries this hub's build, so they update themselves when the hub is upgraded." },
  { env: "TAILBEE_DOMAIN", yaml: "tls.domain", default: "unset", group: "HTTPS", type: "string", description: "Public name: Tailbee gets and renews a Let's Encrypt certificate itself, listens on 443 (and 80 for challenges and redirects), and links use https://<domain>." },
  { env: "TAILBEE_ACME_EMAIL", yaml: "tls.email", default: "unset", group: "HTTPS", type: "string", description: "Contact address for the certificate authority (expiry notices)." },
  { env: "TAILBEE_TLS_CERT", yaml: "tls.cert_file", default: "unset", group: "HTTPS", type: "string", description: "Bring your own certificate (PEM); reloaded when the file changes, e.g. after certbot renews it." },
  { env: "TAILBEE_TLS_KEY", yaml: "tls.key_file", default: "unset", group: "HTTPS", type: "string", description: "The private key for TAILBEE_TLS_CERT." },
  { env: "TAILBEE_TLS_SELF_SIGNED", yaml: "tls.self_signed", default: "false", group: "HTTPS", type: "bool", description: "HTTPS with a generated self-signed certificate (LANs). Join commands include its fingerprint, which agents pin." },
  { env: "TAILBEE_HTTP_ADDR", yaml: "tls.http_addr", default: ":80 with a domain", group: "HTTPS", type: "string", description: "Plain-HTTP listener for certificate challenges and redirects to HTTPS." },
  { env: "TAILBEE_ACME_DIRECTORY", yaml: "tls.acme_directory", default: "Let's Encrypt", group: "HTTPS", type: "string", description: "Another ACME certificate authority (e.g. Let's Encrypt staging, ZeroSSL, a private CA)." },
  { env: "TAILBEE_ACME_CA", yaml: "tls.acme_ca_file", default: "unset", group: "HTTPS", type: "string", description: "Extra root certificate to trust when talking to the ACME server (private CAs, testing)." },
  { env: "TAILBEE_LOG_LEVEL", yaml: "log_level", default: "info", group: "Diagnostics", type: "string", description: "Tailbee's own log level: debug, info, warn or error." },
  { env: "TAILBEE_LOG_FORMAT", yaml: "log_format", default: "text", group: "Diagnostics", type: "string", description: "Tailbee's own log format: text, or json for structured logs." },
  { env: "TAILBEE_PPROF", default: "unset", group: "Diagnostics", type: "bool", description: "Set to 1 to expose Go's profiler at /debug/pprof. Only for debugging." },
  { env: "TAILBEE_DOCKER", yaml: "docker.enabled", default: "true", group: "Docker", type: "bool", description: "Discover and tail containers through the Docker API." },
  { env: "TAILBEE_DOCKER_HOST", yaml: "docker.host", default: "DOCKER_HOST, or the local socket", group: "Docker", type: "string", description: "Docker daemon endpoint, e.g. unix:///var/run/docker.sock or tcp://socket-proxy:2375." },
  { env: "TAILBEE_DOCKER_BACKFILL", yaml: "docker.backfill", default: "500", group: "Docker", type: "int", description: "Lines read from a container's existing log the first time Tailbee sees it. After that it resumes from its checkpoint." },
  { env: "TAILBEE_DOCKER_IGNORE_LABEL", yaml: "docker.ignore_label", default: "tailbee.ignore", group: "Docker", type: "string", description: "Containers carrying this label are not tailed, unless its value is \"false\". Tailbee always skips its own container." },
  { env: "TAILBEE_DOCKER_STATS", yaml: "docker.stats", default: "true", group: "Docker", type: "bool", description: "Sample each running container's CPU, memory, network and disk every 5 seconds for the Resources panel. Kept in memory only." },
  { env: "TAILBEE_VERCEL_TOKEN", yaml: "vercel.token", default: "unset", group: "Vercel", type: "string", description: "A Vercel access token (vercel.com/account/tokens). Set it and Tailbee follows the runtime logs of your projects' production deployments." },
  { env: "TAILBEE_VERCEL_TEAM", yaml: "vercel.team", default: "unset", group: "Vercel", type: "string", description: "Team ID (team_…) or slug, for projects owned by a team rather than your personal account." },
  { env: "TAILBEE_VERCEL_PROJECTS", yaml: "vercel.projects", default: "all", group: "Vercel", type: "list", description: "Comma-separated project names or IDs to follow; unset follows every project the token can see." },
  { env: "TAILBEE_VERCEL_API_URL", yaml: "vercel.api_url", default: "https://api.vercel.com", group: "Vercel", type: "string", description: "Vercel's API address; change it only to go through a proxy." },
  { env: "TAILBEE_DATA_DIR", yaml: "data_dir", default: "./data (/data in the image)", group: "Storage", type: "string", description: "Where logs, the metadata database and secret.key are stored." },
  { env: "TAILBEE_RETENTION", yaml: "retention.max_age", default: "7d", group: "Storage", type: "duration", description: "Maximum age of stored lines. Whole days are dropped once they are older." },
  { env: "TAILBEE_RETENTION_SIZE", yaml: "retention.max_size", default: "5GB", group: "Storage", type: "size", description: "Maximum disk usage. When it is exceeded, the oldest days are dropped first." },
  { env: "TAILBEE_DEMO", yaml: "demo.enabled", default: "false", group: "Demo", type: "bool", description: "Start demo mode: a simulated five-service shop with a scripted incident every period." },
  { env: "TAILBEE_DEMO_PERIOD", yaml: "demo.period", default: "10m", group: "Demo", type: "duration", description: "Length of one demo incident cycle." },
  { env: "TAILBEE_DEMO_BACKFILL", yaml: "demo.backfill", default: "1h", group: "Demo", type: "duration", description: "History generated when demo mode starts, so charts have data immediately." },
  { env: "TAILBEE_SANDBOX", yaml: "sandbox.enabled", default: "false", group: "Demo", type: "bool", description: "Run as a public demo: a shared admin account shown on the sign-in page, alert deliveries switched off, account changes refused, and visitors' changes reset on a schedule. Use with TAILBEE_DEMO=true and TAILBEE_DOCKER=false." },
  { env: "TAILBEE_SANDBOX_USER", yaml: "sandbox.user", default: "demo", group: "Demo", type: "string", description: "Sandbox: the shared account's username." },
  { env: "TAILBEE_SANDBOX_PASSWORD", yaml: "sandbox.password", default: "tailbee-demo", group: "Demo", type: "string", description: "Sandbox: the shared account's password, shown on the sign-in page." },
  { env: "TAILBEE_SANDBOX_RESET", yaml: "sandbox.reset", default: "24h", group: "Demo", type: "duration", description: "Sandbox: how often rules, channels, saved searches, tokens and extra users made by visitors are wiped and the sample content restored." },
  { env: "TAILBEE_AUTH", yaml: "auth.mode", default: "local", group: "Authentication", type: "string", description: "local (accounts stored in Tailbee), proxy (trust a reverse proxy's user header) or none (no sign-in)." },
  { env: "TAILBEE_ADMIN_USER", yaml: "auth.admin_user", default: "admin", group: "Authentication", type: "string", description: "Username for the admin created at startup with TAILBEE_ADMIN_PASSWORD." },
  { env: "TAILBEE_ADMIN_PASSWORD", yaml: "auth.admin_password", default: "unset", group: "Authentication", type: "string", description: "Create this admin on first start and skip the setup page. At least 10 characters." },
  { env: "TAILBEE_SETUP_CODE", default: "random", group: "Authentication", type: "string", description: "Fix the one-time setup code instead of generating one (useful for automation and tests)." },
  { env: "TAILBEE_SESSION_TTL", yaml: "auth.session_ttl", default: "30d", group: "Authentication", type: "duration", description: "How long a browser session lasts. It is extended while in use." },
  { env: "TAILBEE_SECURE_COOKIE", default: "false", group: "Authentication", type: "bool", description: "Always mark the session cookie Secure. It already is for HTTPS requests, including through a trusted proxy." },
  { env: "TAILBEE_METRICS_PUBLIC", yaml: "auth.metrics_public", default: "false", group: "Authentication", type: "bool", description: "Serve /metrics without an API token." },
  { env: "TAILBEE_TRUSTED_PROXIES", yaml: "auth.trusted_proxies", default: "127.0.0.1,::1", group: "Authentication", type: "list", description: "Addresses or CIDRs allowed to set X-Forwarded-For / X-Forwarded-Proto, and the proxy user header in proxy mode." },
  { env: "TAILBEE_AUTH_PROXY_HEADER", yaml: "auth.proxy.header", default: "Remote-User", group: "Authentication", type: "string", description: "Proxy mode: the header that carries the signed-in username." },
  { env: "TAILBEE_AUTH_PROXY_DEFAULT_ROLE", yaml: "auth.proxy.default_role", default: "viewer", group: "Authentication", type: "string", description: "Proxy mode: role for users seen for the first time (viewer or admin)." },
  { env: "TAILBEE_AUTH_PROXY_ADMINS", yaml: "auth.proxy.admins", default: "none", group: "Authentication", type: "list", description: "Proxy mode: comma-separated usernames that are always admins." },
  { env: "TAILBEE_SECRET_KEY", yaml: "secret_key", default: "generated secret.key", group: "Secrets", type: "string", description: "Key that encrypts alert channel credentials: base64 of 32 bytes, or any passphrase (hashed with SHA-256)." },
];
