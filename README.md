# Tailbee

**Container log intelligence with Dozzle-level simplicity.** One `docker run` gives you a
live, searchable, persistent view of every container's logs — a single ~19 MB static binary
with the web UI embedded, no external database, nothing to configure.

![Overview](docs/screenshots/overview-dark.png)

Free and open source ([AGPL-3.0](LICENSE)). Live tail, search, log patterns, anomaly
detection and incidents, alerts (Slack, Teams, Discord, Telegram, email, webhooks), live CPU
and memory, and multi-host: other servers, Kubernetes clusters and Vercel projects feed one hub.

**Try it first:** [the live demo](https://tailbee-demo.onrender.com) runs in your browser, nothing to install.

## Your own app, in one minute

No Docker, account or configuration needed:

```sh
curl -fsSL https://raw.githubusercontent.com/kidyoh/tailbee/main/frontend/public/install.sh | sh
tailbee run npm run dev          # any command: python app.py, go run ., cargo run…
```

Your app runs exactly as before. Tailbee prints a link that opens its logs, already signed in:
live, searchable, grouped into patterns, and still there after a crash.

| | |
| --- | --- |
| `tailbee` | everything on this computer: Docker containers, PM2 apps, your runs |
| `tailbee follow 'logs/*.log'` | log files, through rotation |
| `my-app 2>&1 \| tailbee` | anything you can pipe |

It listens on 127.0.0.1 only, and keeps its data in `~/.tailbee`.

## On a server

On a Linux server or a Mac, one command installs it and a short guided setup creates your
admin account, points your domain, gets HTTPS and runs Tailbee as a service:

```sh
curl -fsSL https://raw.githubusercontent.com/kidyoh/tailbee/main/frontend/public/install.sh | sh
sudo tailbee setup
```

Or with Docker:

```sh
docker run -d --name tailbee -p 7070:7070 \
  -v /var/run/docker.sock:/var/run/docker.sock:ro \
  -v tailbee-data:/data \
  -e TAILBEE_ADMIN_PASSWORD=change-me-please \
  ghcr.io/kidyoh/tailbee:latest
```

Open <http://localhost:7070> and sign in as `admin`. Every container on the host appears
within a second. (Leave out `TAILBEE_ADMIN_PASSWORD` and the first visit asks for a one-time
setup code from `docker logs tailbee 2>&1 | grep setup_code` instead.)

**More servers:** on the hub, **Hosts → Add a host** gives one command per server
(`curl … | sudo sh`), a `kubectl apply` for a cluster, SSH, cloud-init and Ansible snippets.
Agents dial out over HTTPS and update themselves with the hub.

No containers handy? Start demo mode:

```sh
docker run --rm -p 7070:7070 -e TAILBEE_DEMO=true -e TAILBEE_DOCKER=false \
  -e TAILBEE_ADMIN_PASSWORD=demo-password ghcr.io/kidyoh/tailbee:latest   # sign in as admin
```

Demo mode simulates a five-service shop (gateway, api, worker, db, cache) with realistic
mixed-format logs and request IDs that flow across services. Every ten minutes an incident
plays out, rotating through four scenarios: a deploy that exhausts the database pool and
cascades into a worker crash loop, a buggy API release that is rolled back, a worker memory
leak ending in an OOM kill, and a cache that hits its memory limit.

Downloads for Linux, macOS and Windows are on the
[releases page](https://github.com/kidyoh/tailbee/releases), with SHA-256 checksums.

### Without Docker

```sh
make build            # builds the UI and bin/tailbee (needs Go 1.26+ and Node 22+)
./bin/tailbee serve    # http://localhost:7070, data in ./data
TAILBEE_DEMO=1 ./bin/tailbee
```

### Compose

`deploy/docker-compose.yml` (with the Docker socket) and `deploy/docker-compose.demo.yml`
(demo only) are ready to use.

## Features

**Live logs** — real-time tail of every container with auto-discovery of new, stopped and
removed containers. Merged view or up to four containers side by side, ANSI colors, JSON
lines summarised and expandable into a tree, automatic level detection (JSON/logfmt fields,
level words, klog, Go panics, HTTP access-log status codes, stack-trace continuation lines),
level toggles, query-language filters, regex highlight rules, pause/resume (<kbd>Space</kbd>),
jump to live (<kbd>End</kbd>), download, and a per-second volume histogram. The view stays
smooth at 100k+ lines.

**Persistence & search** — every line is stored with configurable retention (by age, by
total size, and per container/label). Full-text search with structured filters:

```text
level:error container:api "timeout" since:2h
level:>=warn -container:gateway status:>=500 route:/api/orders*
request_id:4b1c9e0a /time(d)?\s*out/i -healthz
```

| Term | Meaning |
| --- | --- |
| `word`, `"a phrase"`, `pre*` | full-text match (case-insensitive), prefix with `*` |
| `-term` | exclude (works on any term) |
| `level:error,warn` · `level:>=warn` | levels: trace, debug, info, warn, error, fatal, unknown |
| `container:api*` · `project:` · `service:` · `image:` · `host:` | container metadata, `*` wildcards, comma = OR |
| `stream:stderr` | output stream |
| `request_id:` (`rid:`, `trace:`) | correlation ID extracted from JSON, logfmt or text |
| `field:value` · `field:>=500` | any JSON/logfmt field (nested keys as `a.b.c`), numeric comparisons |
| `/regex/i` | regular expression on the line |
| `since:2h` · `until:2026-10-15T18:00` | time bounds (durations: s, m, h, d, w) |

Explore adds a brushable histogram, a field sidebar with value distributions (click to filter,
Alt-click to exclude), autocomplete for keys, containers, levels and field values, query
history and saved searches. Click any line for a context drawer with the surrounding lines
from **all containers** at that moment.

**Overview** — KPI strip (containers, health, live log rate, error ratio, active incidents,
storage) with sparklines, a stacked log-volume chart by level with incident bands and
deploy/OOM markers, a honeycomb fleet map (health colour, volume, a pulse on new errors), a
containers × time error heatmap, recent incidents, the noisiest patterns, a containers table
and recent errors.
Drag across any chart to zoom: the time range is global, so every view follows.

**Patterns** — every line is clustered into a template as it arrives (a Drain-style miner per
container and level), with variables masked as `NUM`, `IP`, `UUID`, `HEX`, `TS`, `ID` or `*`.
Browse them as a treemap or sunburst, see which are new, open a pattern's volume over time,
jump to its lines with `template:<id>`, or compare the current range with the previous one
to see what appeared, grew, shrank or disappeared.

![Patterns](docs/screenshots/patterns-dark.png)

**Anomalies & incidents** — Tailbee learns a baseline per container and pattern (robust EWMA
with an hour-of-day profile) and flags error spikes, pattern surges, new error patterns,
containers that go silent, restart loops, OOM kills and crashes. Anomalies close together in
time are grouped into an incident with a severity, a title and a timeline that includes the
deploys, exits and restarts around it. Mark an anomaly as expected to mute it for an hour,
a day, a week or for good.

![Anomalies](docs/screenshots/anomalies-dark.png)

**Alerts** — rules on any query (`count > N in 5m`, or `<` to catch silence) or on incidents
above a severity, delivered to Slack, Discord, Telegram, email (SMTP) or a signed webhook
(`X-Tailbee-Signature: sha256=…` over the body). Rules have cooldowns and quiet hours
(critical alerts still go out). Alerts that fire together are grouped into one message, and
every notification is kept in history with its delivery status. While you edit a rule, the
builder replays the last seven days and shows when it would have fired.

![Rule builder](docs/screenshots/alerts-builder-dark.png)

**Accounts and API tokens** — sign-in is on by default. Admins manage alerts, demo mode and
users; viewers get read-only access (and can save searches). Each user can create API tokens
(`Authorization: Bearer tbee_…`) for scripts and for Prometheus to scrape `/metrics`, and can
see and sign out their sessions. Behind Authelia, Authentik or oauth2-proxy, set
`TAILBEE_AUTH=proxy` to trust the proxy's user header instead. See [Security](#security).

**Keyboard first** — <kbd>Ctrl/⌘ K</kbd> command palette, <kbd>/</kbd> search, <kbd>g o</kbd>
overview, <kbd>g l</kbd> live logs, <kbd>g e</kbd> explore, <kbd>g p</kbd> patterns,
<kbd>g a</kbd> anomalies, <kbd>g r</kbd> alert rules, <kbd>[</kbd> sidebar,
<kbd>t</kbd> theme, <kbd>?</kbd> all shortcuts. Dark and light themes follow the system with a
manual toggle.

## Configuration

Everything has a default. Settings come from environment variables, optionally a YAML file
(`TAILBEE_CONFIG`, or `./config.yaml`); environment variables win. See
[`config.example.yaml`](config.example.yaml).

| Variable | Default | |
| --- | --- | --- |
| `TAILBEE_ADDR` | `:7070` | listen address |
| `TAILBEE_DATA_DIR` | `./data` (`/data` in the image) | storage directory |
| `TAILBEE_RETENTION` | `7d` | maximum age |
| `TAILBEE_RETENTION_SIZE` | `5GB` | maximum disk usage (oldest days dropped first) |
| `TAILBEE_DOCKER` | `true` | Docker discovery |
| `TAILBEE_DOCKER_HOST` | `DOCKER_HOST` or local socket | daemon endpoint |
| `TAILBEE_DOCKER_BACKFILL` | `500` | lines read from a container's existing log the first time it is seen |
| `TAILBEE_DOCKER_IGNORE_LABEL` | `tailbee.ignore` | containers with this label are skipped |
| `TAILBEE_DEMO` | `false` | start demo mode |
| `TAILBEE_DEMO_PERIOD` / `TAILBEE_DEMO_BACKFILL` | `10m` / `1h` | incident cycle and generated history |
| `TAILBEE_SANDBOX` | `false` | public demo: shared admin account on the sign-in page, no alert deliveries, account changes refused, visitors' changes reset every `TAILBEE_SANDBOX_RESET` (`24h`); see [`deploy/huggingface`](deploy/huggingface) |
| `TAILBEE_PUBLIC_URL` | the listen address | base URL for links in alert notifications |
| `TAILBEE_AUTH` | `local` | `local` (accounts), `proxy` (trusted reverse-proxy header) or `none` |
| `TAILBEE_ADMIN_USER` / `TAILBEE_ADMIN_PASSWORD` | `admin` / unset | create this admin on first start instead of using the setup page |
| `TAILBEE_SETUP_CODE` | random | fix the one-time setup code (automation) |
| `TAILBEE_SESSION_TTL` | `30d` | session lifetime (extended while in use) |
| `TAILBEE_METRICS_PUBLIC` | `false` | serve `/metrics` without a token |
| `TAILBEE_TRUSTED_PROXIES` | `127.0.0.1,::1` | addresses whose `X-Forwarded-For`/`-Proto` (and proxy user header) are trusted |
| `TAILBEE_AUTH_PROXY_HEADER` / `_DEFAULT_ROLE` / `_ADMINS` | `Remote-User` / `viewer` / none | proxy mode: user header, role for new users, usernames that are always admins |
| `TAILBEE_SECURE_COOKIE` | `false` | always mark the session cookie `Secure` (it is already for HTTPS requests) |
| `TAILBEE_SECRET_KEY` | generated `secret.key` | key that encrypts alert channel credentials at rest |
| `TAILBEE_LOG_LEVEL` / `TAILBEE_LOG_FORMAT` | `info` / `text` | Tailbee's own logs (`json` for structured) |
| `TAILBEE_PPROF` | unset | `1` exposes `/debug/pprof` |

Per-container retention rules (`retention.rules`) are YAML-only.

### Security

* The image runs as root by default because the Docker socket is root-owned. Tailbee only
  makes read calls. To run unprivileged:
  `--user 65532 --group-add $(stat -c %g /var/run/docker.sock)`.
* `:ro` on a socket mount does **not** make the Docker API read-only; use a socket proxy
  (for example `tecnativa/docker-socket-proxy` with only `CONTAINERS=1 EVENTS=1`) and point
  `TAILBEE_DOCKER_HOST` at it if you need that guarantee.
* **Sign-in** is required for the API, the live streams and `/metrics`. Only `/healthz` and
  the UI's static files are public.
  * Passwords are hashed with argon2id (minimum 10 characters, no composition rules).
  * Sessions are random 256-bit tokens in an `HttpOnly`, `SameSite=Lax` cookie (`Secure`
    over HTTPS). Only their SHA-256 is stored, and they slide for 30 days.
  * State-changing requests made with the cookie must come from Tailbee's own pages
    (Fetch Metadata / `Origin` check).
  * Failed sign-ins are slowed down per client address, with exponential delays after five
    failures. Behind a reverse proxy, list it in `TAILBEE_TRUSTED_PROXIES` so the real
    client address is used.
* **Locked out?** Run `docker exec tailbee /tailbee reset-password admin`. It prints a new
  password, re-enables the account as admin and signs it out everywhere.
* **Alert channel credentials** (webhook URLs, bot tokens, SMTP passwords) are encrypted
  with AES-256-GCM, and the API never returns them.
  * The key comes from `TAILBEE_SECRET_KEY`, or from `secret.key` (mode 0600) generated in
    the data directory.
  * Set the env var to keep the key out of the data volume and its backups. If the key is
    lost, the channels must be re-entered.
* `TAILBEE_AUTH=none` turns authentication off entirely, for use behind another gateway.
  Tailbee logs a warning at startup when it is set.

## Architecture

```text
Docker socket ──▶ watcher (discovery + one reader per container, resumes from checkpoints)
                     │
demo simulator ──────┤
                     ▼
              ingest pipeline ── parse (ANSI, JSON/logfmt, level, request ID)
                     │            assign IDs + template ─▶ live hub ─▶ SSE tails
                     │            per-minute aggregates ─▶ anomaly engine ─▶ incidents ─▶ alerts
                     ▼
              SQLite store: one file per UTC day (logs + contentless FTS5 index),
              meta.db (sources, minute/hour rollups, checkpoints, saved searches,
                       templates, events, anomalies, incidents, alert rules/channels/history)
                     │
              REST /api/v1 + SSE /api/v1/stream (huma, OpenAPI generated) ── embedded SPA
```

* **Storage**: pure-Go SQLite (no CGO). Day shards make age retention a file delete and keep
  indexes small; searches walk shards newest-first and stop when a page is full. Text
  queries stream matches from the FTS index; equality field filters use the index as a
  prefilter. Rollup tables answer metadata-only histograms over long ranges in milliseconds.
* **Backpressure**: Docker buffers container output in its log driver, so readers apply
  backpressure (they lag, never drop). Only slow live-tail browsers can miss lines; they are
  told how many, and the lines remain searchable.
* **API**: REST + SSE defined in Go with [huma](https://huma.rocks); the spec lives in
  [`api/openapi.json`](api/openapi.json) (a test fails if it drifts) and the TypeScript types
  in `web/src/lib/api/schema.d.ts` are generated from it (`make openapi`). Interactive docs at
  `/api/v1/docs`. Prometheus metrics at `/metrics`.
* **Intelligence**: the ingest pipeline assigns each line a template (`internal/templates`)
  and feeds per-minute aggregates to the anomaly engine (`internal/anomaly`), which works in
  event time, so backfilled history yields the same incidents as live traffic. Anomaly and
  incident notifications go to the SSE stream and to the alert manager (`internal/alerts`),
  which evaluates query rules every 30 s.
* **Frontend** (`web/`): React 19, strict TypeScript, Vite, Tailwind v4 with OKLCH design
  tokens, Radix primitives, TanStack Router/Query/Virtual, Zustand, cmdk, and D3 for every
  chart (SVG coloured by the same CSS tokens, so both themes match). Built into
  `internal/web/dist` and embedded with `go:embed`.

## Development

```sh
make dev                     # backend in demo mode on :7070
cd web && npm run dev        # UI with hot reload on :5173 (proxies /api)

make test                    # go vet + go test + tsc + vitest
make test-integration        # Docker discovery against a real daemon
make e2e                     # Playwright flows against the built binary
TAILBEE_PERF=1 npx playwright test perf   # (in web/) 100k-line scroll benchmark
make loadtest                # ingest throughput, CPU, memory and search latency
go run ./scripts/loadtest -history 168h -lines 5000000   # 7-day search benchmark
make openapi                 # after changing API handlers
```

The website (Next.js, deployed on Vercel) lives in [`frontend/`](frontend/README.md);
brand assets are in [`brand/`](brand/README.md); releases are built with
[`scripts/release/release.sh`](scripts/release/release.sh) and published on GitHub.

Repository layout: `cmd/hub` (the binary), `cmd/agent` (milestone 4), `internal/{ingest,
templates,anomaly,alerts,storage,docker,demo,api,server,web,config,registry,metrics,model}`, `web/src/{app,components,
features,lib}`, `deploy/`, `scripts/loadtest`, `docs/`.

## Roadmap

1. **Foundation** ✅ — discovery, live streaming, ingest, storage, search, overview, demo mode.
2. **Intelligence** ✅ — Drain templates, anomaly engine, incidents, alerts; Patterns, error
   heatmap, fleet hex grid, Anomalies & Incidents, Alerts pages.
3. AI copilot — provider abstraction, tool-calling agent, redaction, cited streaming answers.
4. Correlation + fleet — request timelines, service graph, gRPC/mTLS agents.
5. Actions + access — container actions, exec, fine-grained RBAC, audit log, OIDC (local
   accounts, roles, API tokens and proxy auth already ship).
6. Scale — ClickHouse backend, Kubernetes, hardening.

Milestone notes: [M1](docs/milestones/m1.md) · [M2](docs/milestones/m2.md) ·
[M2.1 — authentication](docs/milestones/m2.1.md). Screenshots of
every page in both themes are in [`docs/screenshots`](docs/screenshots) (regenerate with
`node web/scripts/screenshots.mjs` against a running demo).

## License

Tailbee is free software under the [GNU Affero General Public License v3.0](LICENSE): use it,
self-host it and change it freely; if you offer a modified Tailbee to others over a network,
share your changes under the same license.
