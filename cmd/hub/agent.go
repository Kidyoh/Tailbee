package main

import (
	"context"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/kidyoh/tailbee/internal/api"
	"github.com/kidyoh/tailbee/internal/certs"
	"github.com/kidyoh/tailbee/internal/config"
	"github.com/kidyoh/tailbee/internal/docker"
	"github.com/kidyoh/tailbee/internal/fleet"
	"github.com/kidyoh/tailbee/internal/kube"
	"github.com/kidyoh/tailbee/internal/storage/query"
	"github.com/kidyoh/tailbee/internal/storage/sqlite"
)

// image is the container image join commands use: this version's tag for releases.
func image() string {
	if regexp.MustCompile(`^v?\d+\.\d+\.\d+$`).MatchString(version) {
		return "ghcr.io/kidyoh/tailbee:" + strings.TrimPrefix(version, "v")
	}
	return "ghcr.io/kidyoh/tailbee:latest"
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// defaultAgentState is where an agent keeps its credentials: the system location when it
// is writable (root, or the image's volume), else the user's state directory.
func defaultAgentState() string {
	sys := "/var/lib/tailbee-agent/state.json"
	if err := os.MkdirAll(filepath.Dir(sys), 0o700); err == nil {
		if f, err := os.CreateTemp(filepath.Dir(sys), ".probe"); err == nil {
			f.Close()
			os.Remove(f.Name())
			return sys
		}
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "tailbee", "agent.json")
	}
	return ""
}

const agentUsage = `usage: tailbee agent --hub https://logs.example.com --token tbee_join_…

Ships this host's container logs to a Tailbee hub. Create a join token on the hub under
Hosts → Add a host (or "tailbee hosts token" on the hub). The token is only needed the first
time: the agent saves its own credentials and reuses them.

Flags (or environment variables):
`

func runAgent(args []string) error {
	fs := flag.NewFlagSet("agent", flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, agentUsage); fs.PrintDefaults() }
	hub := fs.String("hub", envOr("TAILBEE_HUB", ""), "hub address (TAILBEE_HUB)")
	token := fs.String("token", envOr("TAILBEE_JOIN_TOKEN", ""), "join token (TAILBEE_JOIN_TOKEN)")
	name := fs.String("name", envOr("TAILBEE_AGENT_NAME", ""), "host name shown on the hub (TAILBEE_AGENT_NAME; default: the Docker host name)")
	state := fs.String("state", envOr("TAILBEE_AGENT_STATE", ""), "credentials file (TAILBEE_AGENT_STATE)")
	dockerHost := fs.String("docker-host", envOr("TAILBEE_DOCKER_HOST", ""), "Docker endpoint (TAILBEE_DOCKER_HOST; default: DOCKER_HOST or the local socket)")
	fingerprint := fs.String("fingerprint", envOr("TAILBEE_FINGERPRINT", ""), "pin the hub's certificate, sha256:<hex> (TAILBEE_FINGERPRINT)")
	insecure := fs.Bool("insecure-http", envOr("TAILBEE_INSECURE_HTTP", "") == "true", "allow a plain http:// hub (labs only)")
	backfill := fs.Int("backfill", 500, "lines read from a container's existing log the first time it is seen")
	_, inCluster := os.LookupEnv("KUBERNETES_SERVICE_HOST")
	k8s := fs.Bool("kubernetes", envOr("TAILBEE_KUBERNETES", "") == "true" || inCluster, "collect a Kubernetes node's pods instead of Docker (default inside a cluster)")
	logRoot := fs.String("log-root", envOr("TAILBEE_LOG_ROOT", "/var/log/pods"), "Kubernetes: where the kubelet writes pod logs")
	node := fs.String("node", envOr("NODE_NAME", ""), "Kubernetes: this node's name (NODE_NAME, from the downward API)")
	cluster := fs.String("cluster", envOr("TAILBEE_CLUSTER", "kubernetes"), "Kubernetes: cluster name, shown with the nodes (TAILBEE_CLUSTER)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *hub == "" {
		fs.Usage()
		return errors.New("--hub is required")
	}
	if *state == "" {
		*state = defaultAgentState()
	}
	cfg := config.Default()
	cfg.LogLevel, cfg.LogFormat = envOr("TAILBEE_LOG_LEVEL", "info"), envOr("TAILBEE_LOG_FORMAT", "text")
	log := newLogger(cfg).With("component", "agent")
	slog.SetDefault(log)
	if *insecure {
		log.Warn("agent: plain HTTP to the hub: the token and logs cross the network unencrypted")
	}

	kind := fleet.KindDocker
	if *k8s {
		kind = fleet.KindKubernetes
	}
	ag, err := fleet.NewAgent(fleet.AgentConfig{Hub: *hub, Token: *token, StateFile: *state, Insecure: *insecure, Fingerprint: *fingerprint,
		Version: version, Kind: kind}, log)
	if err != nil {
		return err
	}
	if *k8s {
		return runKubernetesAgent(ag, log, *name, *node, *cluster, *logRoot)
	}
	self, _ := os.Hostname()
	w, err := docker.New(docker.Options{Host: *dockerHost, Backfill: *backfill, IgnoreLabel: "tailbee.ignore", SelfID: self}, ag, log)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Docker first: the agent enrolls under the daemon's name and engine ID.
	var host, engine string
	for delay := time.Second; ; delay = min(delay*2, 30*time.Second) {
		if host, err = w.Ping(ctx); err == nil {
			_, engine = w.Identity()
			break
		}
		log.Warn("agent: cannot reach Docker, retrying", "err", err, "in", delay)
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return nil
		}
	}
	if *name != "" {
		host = *name
	}
	if err := ag.Enroll(ctx, host, "docker:"+engine); err != nil {
		return err
	}
	ag.Readers = func() int { return w.Status().Readers }
	log.Info("agent: shipping logs", "hub", *hub, "host", ag.Name(), "state", *state)

	watchDone := make(chan struct{})
	wctx, stopWatch := context.WithCancel(ctx)
	go func() { w.Run(wctx); close(watchDone) }()
	err = ag.Run(ctx)
	stopWatch()
	<-watchDone
	if errors.Is(err, fleet.ErrRevoked) {
		return fmt.Errorf("%w; remove the host on the hub and join again to reconnect it", err)
	}
	return err
}

// runKubernetesAgent ships one node's pods: log files from the kubelet, metadata and status
// from the Kubernetes API.
func runKubernetesAgent(ag *fleet.Agent, log *slog.Logger, name, node, cluster, logRoot string) error {
	if node == "" {
		node, _ = os.Hostname()
	}
	if name == "" {
		name = node
	}
	if _, err := os.Stat(logRoot); err != nil {
		return fmt.Errorf("pod logs at %s: %w (mount the node's /var/log/pods)", logRoot, err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	api, err := kube.InCluster()
	if err != nil {
		log.Warn("kubernetes: no API access; containers get metadata from their log paths only", "err", err)
		api = nil
	}
	if err := ag.Enroll(ctx, name, "k8s:"+cluster+"/"+node); err != nil {
		return err
	}
	n := &kube.Node{Name: name, LogRoot: logRoot, API: api, Sink: ag, Log: log}
	ag.Readers = n.Readers
	ag.Runtime = "Kubernetes (" + cluster + ")"
	log.Info("agent: shipping a Kubernetes node", "hub", ag.Name(), "node", node, "cluster", cluster)
	nctx, stopNode := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { n.Run(nctx); close(done) }()
	err = ag.Run(ctx)
	stopNode()
	<-done
	if errors.Is(err, fleet.ErrRevoked) {
		return fmt.Errorf("%w; remove the host on the hub and join again to reconnect it", err)
	}
	return err
}

const hostsUsage = `usage: tailbee hosts token [--name NAME] [--uses N] [--expires 24h] [--hub URL]

Creates a join token on this hub (run it where the hub's data directory is, e.g.
docker exec tailbee /tailbee hosts token) and prints the commands that add a host.
`

// runHosts manages hosts from the command line, for servers without a browser at hand.
func runHosts(args []string) error {
	if len(args) == 0 || args[0] != "token" {
		fmt.Fprint(os.Stderr, hostsUsage)
		return errors.New("unknown hosts command")
	}
	fs := flag.NewFlagSet("hosts token", flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, hostsUsage); fs.PrintDefaults() }
	name := fs.String("name", "", "a label for the token, e.g. the host it is for")
	uses := fs.Int("uses", 1, "how many hosts may join with it (0 = unlimited, for a Kubernetes DaemonSet)")
	expires := fs.String("expires", "24h", "expiry, e.g. 24h or 7d (0 = never)")
	hubURL := fs.String("hub", "", "the address agents will dial (default: TAILBEE_PUBLIC_URL)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	var ttl time.Duration
	if *expires != "0" && *expires != "" {
		if ttl, err = query.ParseDuration(*expires); err != nil {
			return fmt.Errorf("--expires: %w", err)
		}
	}
	store, err := sqlite.Open(cfg.DataDir, slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	if err != nil {
		return err
	}
	defer store.Close()
	h := fleet.NewHub(store, nil, nil, nil, nil)
	tok, info, err := h.CreateJoinToken(context.Background(), *name, *uses, ttl)
	if err != nil {
		return err
	}
	hub := *hubURL
	if hub == "" {
		hub = cfg.PublicURL
	}
	if hub == "" {
		hub = "https://YOUR-HUB-ADDRESS"
	}
	fp := ""
	if cfg.TLS.SelfSigned {
		if b, err := os.ReadFile(func() string { c, _ := certs.SelfSignedPaths(cfg.DataDir); return c }()); err == nil {
			if blk, _ := pem.Decode(b); blk != nil {
				fp = certs.Fingerprint(blk.Bytes)
			}
		}
	}
	cmds := api.JoinCommandsFor(strings.TrimRight(hub, "/"), tok, image(), fp)
	usesText := fmt.Sprintf("%d host(s)", info.UsesLeft)
	if info.UsesLeft < 0 {
		usesText = "any number of hosts"
	}
	expiry := "never expires"
	if !info.ExpiresAt.IsZero() {
		expiry = "expires " + info.ExpiresAt.Local().Format("2006-01-02 15:04")
	}
	fmt.Printf("Join token (shown once, for %s, %s):\n\n  %s\n\nAdd a host with Docker:\n\n%s\n\nOr with the binary:\n\n%s\n", usesText, expiry, tok, cmds.Docker, cmds.Binary)
	return nil
}
