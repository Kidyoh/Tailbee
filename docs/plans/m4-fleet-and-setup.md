# Milestone 4 — Fleet (multi-host, Kubernetes) and one-command setup

Two goals, one promise: **from nothing to every container on every host, searchable behind
HTTPS on your own domain, in a few minutes, without editing a file.**

1. **Setup:** `tailbee setup` asks a handful of questions (or takes flags), creates the admin
   account, gets a certificate, points DNS at the server, and starts Tailbee as a service.
2. **Fleet:** one hub, any number of hosts. A host joins with one command (Docker, binary or
   Kubernetes), and its containers appear next to everyone else's, with live tail, search,
   patterns, anomalies, incidents and alerts working across all of them.

## Principles

- **One binary.** `tailbee` is the hub, the agent (`tailbee agent`) and the installer
  (`tailbee setup`). One image, one download, one version to keep in step.
- **Agents dial out.** Agents connect to the hub over plain HTTPS. Nothing listens on the agent
  side, so hosts behind NAT, firewalls, Cloudflare Tunnel, a Kubernetes ingress or a corporate
  proxy all work without opening ports.
- **Never drop a line.** The same rule as today: Docker and the kubelet buffer logs, so agents
  apply backpressure (they lag) instead of dropping. Checkpoints live on the hub, so an agent
  can be wiped and redeployed and still resume exactly where it stopped.
- **Same intelligence everywhere.** Remote lines go through the hub's existing pipeline:
  parsing, templates, anomaly baselines, incidents and alerts are identical for local and
  remote containers. A host is just another dimension (`host:` in queries).
- **Secure by default, simple by default.** Join tokens are shown once and only their hash is
  kept, agents get their own revocable credential, the hub's certificate can be pinned, and
  plain HTTP is refused unless explicitly allowed.

## Part 1 — Fleet

### Agent protocol (HTTPS, versioned under `/api/v1/agent`)

| Call | Purpose |
| --- | --- |
| `POST /agent/enroll` | Join token + host facts (name, OS, runtime, version, machine ID) → agent ID and an agent secret (`tbee_agent_…`). Re-enrolling the same machine returns the same agent. |
| `POST /agent/sources` | Register or update containers (batch). Returns the hub's source ID and **checkpoint** for each, so the agent knows where to resume. |
| `POST /agent/logs` | A gzip'd batch of lines (`source, ts, stream, line`). The hub answers once they are queued in the pipeline; the agent only advances after an answer, so a crash or network drop resends instead of losing lines. Duplicate lines from a resend are dropped by the hub (ts ≤ checkpoint). |
| `POST /agent/events` | Lifecycle events: create, start, die (exit code), restart, OOM, health, destroy, **deploy** (image changed). |
| `POST /agent/heartbeat` | Every 15 s: status, versions, reader count, queue depth, lag. The hub marks a host offline after 45 s of silence and raises a "host silent" anomaly. |

- Batches: up to 1 MiB or 250 ms, whichever comes first, gzip'd JSON. Simple to debug with
  curl, works through any HTTP proxy, and is fast enough for a live tail (sub-second).
- Retries with jittered exponential backoff (1 s → 30 s); the agent's in-memory queue is
  bounded, and when it is full the log readers pause, so Docker keeps the lines meanwhile.
- The hub refuses agents with an incompatible protocol version with a clear message.

### Identity and security

- **Join tokens** (`tbee_join_…`): created in the UI (*Hosts → Add a host*) or with
  `tailbee hosts token`. They can expire, have a use limit (`1` for a single host, unlimited for
  a Kubernetes DaemonSet), and only their hash is stored.
- **Agent credentials:** enrollment exchanges the join token for a per-agent secret. Revoking a
  host invalidates its secret immediately; revoking a join token stops new enrollments only.
- **Transport:** HTTPS required. The join command includes the hub certificate's SHA-256
  fingerprint when the hub uses a self-signed or private-CA certificate, and the agent pins it
  (like `kubeadm join --discovery-token-ca-cert-hash`). `--insecure-http` exists for labs and
  prints a warning on every start.
- Agents are read-only on their host (Docker socket read calls only; Kubernetes RBAC limited to
  `get/list/watch pods` on their node).

### Sources

**Docker (agent or hub).** The existing watcher is refactored behind a `Sink` interface so the
same code feeds either the local pipeline (hub) or the remote client (agent). It gains **deploy
detection**: when a container is recreated for the same Compose service or name with a different
image, a `deploy` event is recorded. This also closes today's gap where only demo mode records
deploys.

**Kubernetes (agent as a DaemonSet).**
- Reads container logs from the node's `/var/log/pods/<ns>_<pod>_<uid>/<container>/<n>.log`
  (CRI format), following kubelet rotation, the same way Fluent Bit and Promtail do: no load
  on the API server.
- Watches pods on its own node through the Kubernetes API (`fieldSelector=spec.nodeName`) for
  metadata (namespace, labels, owner such as Deployment/StatefulSet, node) and status: restarts,
  exit codes, **OOMKilled**, readiness, image changes (→ deploy events).
- Containers appear as `namespace/pod/container`, with `project` = namespace, `service` = the
  owning workload, `host` = node, and Kubernetes labels.
- Install: `kubectl apply -f https://<hub>/api/v1/agent/kubernetes.yaml?token=…` (manifest
  generated by the hub with a namespace, ServiceAccount, minimal RBAC, Secret and DaemonSet),
  or a Helm chart in `deploy/helm/tailbee-agent`.
- The hub itself can run in Kubernetes too (Deployment + PVC + Service), with a manifest and
  Helm chart.

**Later sources** (same agent, same protocol): Podman socket, containerd without Kubernetes,
systemd journal, plain files.

### Hub side

- Tables: `agents` (id, name, machine id, kind docker/kubernetes, version, last seen, status,
  revoked), `join_tokens` (hash, name, expires, uses left).
- Remote sources reuse `sources`, keyed by a globally unique external ID (Docker container ID,
  or `k8s:<pod uid>/<container>`), with `host` set to the agent's host name.
- The registry tracks which agent owns each source; when an agent goes offline its containers
  are shown as *unknown* (not exited) until it returns.
- API: `GET /hosts`, `DELETE /hosts/{id}` (revoke), `POST /hosts/tokens`,
  `GET /hosts/tokens`, `DELETE /hosts/tokens/{id}`.
- UI:
  - a **Hosts** page (status, version, containers, lag, last seen, revoke) and an **Add a host**
    dialog with copy-paste commands for Docker, binary/systemd and Kubernetes;
  - a host column and host filter everywhere (the top bar already has *All hosts*);
  - per-host groups in the sidebar and the fleet honeycomb.
- Anomalies: **host silent** (heartbeat lost) and **agent lagging** (queue growing).

### Testing (on real Docker)

- Unit: protocol encoding, batching, retry/backoff, checkpoint/dedup on resend, token hashing
  and expiry, CRI log parsing, kubelet rotation, deploy detection.
- **Integration on real Docker daemons:** the hub plus two agents, each pointed at its own
  `dockerd` (separate sockets and data roots), running real containers that log, crash,
  restart and get OOM-killed. Assertions: every line arrives exactly once, containers carry
  the right host, events and incidents come through, an agent killed mid-stream resumes
  without gaps or duplicates, a revoked agent is refused.
- **Kubernetes:** CRI files and rotation against fixtures, the pod watcher against a fake API
  server; plus a real cluster (k3s or kind) wherever the environment allows it, with the
  DaemonSet manifest applied as users would.
- Load: an agent sustaining 20k lines/s to a hub on the same machine, measured.

## Part 2 — One-command setup

```text
$ curl -fsSL https://tailbee.uk/install.sh | sh
$ sudo tailbee setup
  ✔ What should this server be?  › Hub (collects logs)  /  Agent (sends this host's logs to a hub)
  ✔ Admin username › admin
  ✔ Admin password › ••••••••••••
  ✔ Address        › logs.example.com
  ✔ Public IP      › 203.0.113.7 (detected)  — DNS points elsewhere
  ✔ DNS            › Create the record with Cloudflare (API token) / I'll add it myself
  ✔ HTTPS          › Let's Encrypt certificate issued for logs.example.com
  ✔ Service        › systemd unit tailbee.service enabled and started
  → Open https://logs.example.com — add hosts with:  tailbee agent --join tbee_join_…@logs.example.com
```

- **Interactive or not:** every question has a flag (`--domain`, `--admin-password`,
  `--dns cloudflare`, `--yes`), so the same command works in scripts and cloud-init.
- **Account:** created directly in the data directory (no setup code needed when the person
  running setup owns the server). Passwords are read without echo and checked for strength.
- **Address and HTTPS:**
  - *Public domain:* built-in automatic HTTPS (Let's Encrypt via ACME, HTTP-01 and TLS-ALPN-01),
    certificates renewed in the background and stored in the data directory. Tailbee listens
    on 443 and redirects 80.
  - *DNS:* setup detects the server's public IP (one explicit request, only during setup) and
    checks what the name resolves to. With a Cloudflare API token it creates or fixes the
    A/AAAA record itself; otherwise it shows the exact record to add and waits until it
    resolves. More DNS providers can plug into the same interface.
  - *Behind my own proxy:* sets the public URL and trusted proxies, prints a ready Caddy/nginx
    snippet.
  - *No inbound ports (home lab):* guided Cloudflare Tunnel setup.
  - *Local only:* `http://localhost:7070`.
- **Run it:** as a systemd service (binary), or writes and starts a `docker-compose.yml`
  (Docker), detected automatically, with `--runtime` to choose.
- **Afterwards:** `tailbee status` (health, URL, certificate expiry, agents),
  `tailbee doctor` (checks DNS, ports, certificate, Docker access, disk), `tailbee upgrade`.
- **Agents:** `tailbee agent install --join …` installs and starts the agent as a service or
  container in one step; the hub's *Add a host* dialog shows exactly that command.

### Testing

- Setup runs non-interactively in CI against a temp directory and checks the account, config
  and generated service/compose files.
- ACME against a local **Pebble** test CA (Let's Encrypt's own test server).
- DNS provider against a fake Cloudflare API; resolution checks against a stub resolver.
- `doctor` checks against deliberately broken setups.

## Order of work

1. **Fleet core:** `Sink` refactor, agent protocol, join tokens and enrollment, the agent for
   Docker, deploy detection, Hosts API and UI, integration test with two real Docker daemons.
2. **Setup:** `tailbee setup` (account, config, service/compose), built-in HTTPS, DNS with
   Cloudflare, `status` and `doctor`, Pebble-backed tests.
3. **Kubernetes:** CRI log tailer, pod watcher, generated manifests and Helm charts, fake-API
   tests and a real cluster where possible.
4. **Docs and site:** fleet, setup and Kubernetes guides; the landing page's install story
   becomes "one command".

Out of scope for this milestone: container actions (start/stop/exec), OIDC and the audit log
(milestone 5), ClickHouse (milestone 6).
