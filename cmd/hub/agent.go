package main

import (
	"context"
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

	"github.com/kidyoh/tailbee/internal/config"
	"github.com/kidyoh/tailbee/internal/docker"
	"github.com/kidyoh/tailbee/internal/fleet"
	"github.com/kidyoh/tailbee/internal/kube"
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
	autoUpdate := fs.Bool("auto-update", envOr("TAILBEE_AGENT_AUTO_UPDATE", "") == "true", "follow the hub's version: download its build and restart into it (TAILBEE_AGENT_AUTO_UPDATE; set by binary installs)")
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
	updateDir := ""
	if *autoUpdate && !*k8s && *state != "" {
		updateDir = filepath.Join(filepath.Dir(*state), "bin")
		// An earlier self-update left a newer build: run that one instead.
		if target, err := fleet.HandoffTarget(updateDir); err == nil {
			return syscall.Exec(target, append([]string{target}, os.Args[1:]...), os.Environ())
		}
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
		Version: version, Kind: kind, UpdateDir: updateDir}, log)
	if err != nil {
		return err
	}
	if *k8s {
		return runKubernetesAgent(ag, log, *name, *node, *cluster, *logRoot)
	}
	self, _ := os.Hostname()
	statsEvery := fleet.StatsInterval
	if envOr("TAILBEE_DOCKER_STATS", "true") == "false" {
		statsEvery = 0
	}
	w, err := docker.New(docker.Options{Host: *dockerHost, Backfill: *backfill, IgnoreLabel: "tailbee.ignore", SelfID: self, StatsEvery: statsEvery}, ag, log)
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
	if err := ag.Enroll(ctx, host, dockerMachineID(engine)); err != nil {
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
	var up *fleet.UpdatedError
	if errors.As(err, &up) {
		return syscall.Exec(up.Path, append([]string{up.Path}, os.Args[1:]...), os.Environ())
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

// dockerMachineID identifies a Docker host: the daemon's engine ID, plus the system's
// machine ID when the agent runs directly on it. Servers cloned from one image after Docker
// first started share the engine ID; their machine IDs differ (cloud images regenerate it on
// first boot), so they stay separate hosts.
func dockerMachineID(engine string) string {
	id := "docker:" + engine
	for _, f := range []string{"/etc/machine-id", "/var/lib/dbus/machine-id"} {
		if b, err := os.ReadFile(f); err == nil {
			if m := strings.TrimSpace(string(b)); len(m) >= 16 && m != "uninitialized" {
				return id + "/" + m
			}
		}
	}
	return id
}
