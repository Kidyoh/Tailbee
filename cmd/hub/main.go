// Command tailbee runs the Tailbee hub: Docker log discovery, ingest, storage, API and UI in
// a single process.
package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/kidyoh/tailbee/internal/alerts"
	"github.com/kidyoh/tailbee/internal/anomaly"
	"github.com/kidyoh/tailbee/internal/api"
	"github.com/kidyoh/tailbee/internal/auth"
	"github.com/kidyoh/tailbee/internal/certs"
	"github.com/kidyoh/tailbee/internal/config"
	"github.com/kidyoh/tailbee/internal/demo"
	"github.com/kidyoh/tailbee/internal/docker"
	"github.com/kidyoh/tailbee/internal/files"
	"github.com/kidyoh/tailbee/internal/fleet"
	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/metrics"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/registry"
	"github.com/kidyoh/tailbee/internal/sandbox"
	"github.com/kidyoh/tailbee/internal/secrets"
	"github.com/kidyoh/tailbee/internal/server"
	"github.com/kidyoh/tailbee/internal/stats"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/sqlite"
	"github.com/kidyoh/tailbee/internal/templates"
	"github.com/kidyoh/tailbee/internal/vercel"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	if cmd != "agent" && cmd != "setup" {
		// After `tailbee setup` with systemd, commands such as `tailbee hosts token` and
		// `tailbee status` find the hub's settings there.
		loadEnvFile("/etc/tailbee/tailbee.env")
	}
	var err error
	switch cmd {
	case "status", "doctor", "hosts", "reset-password":
		useLocalHub()
		if cmd != "doctor" && !configured() {
			if _, err := os.Stat(filepath.Join("data", "meta.db")); err != nil {
				// Don't leave an empty database in whatever folder this is.
				fmt.Fprintln(os.Stderr, "Tailbee isn't set up on this machine yet.\n\n  on your computer:  tailbee\n  on a server:       sudo tailbee setup")
				os.Exit(1)
			}
		}
	}
	switch cmd {
	case "":
		err = plain()
	case "serve":
		err = serve(nil)
	case "openapi":
		err = printOpenAPI()
	case "healthcheck":
		err = healthcheck()
	case "reset-password":
		err = resetPassword(os.Args[2:])
	case "agent":
		if len(os.Args) > 2 && os.Args[2] == "install" {
			err = runSetup(os.Args[3:], "agent")
		} else {
			err = runAgent(os.Args[2:])
		}
	case "setup":
		err = runSetup(os.Args[2:], "")
	case "status":
		err = runStatus()
	case "doctor":
		err = runDoctor()
	case "hosts":
		err = runHosts(os.Args[2:])
	case "version", "--version", "-v":
		fmt.Println(version)
	case "run":
		err = runRun(os.Args[2:])
	case "pipe":
		err = runPipe(os.Args[2:])
	case "follow":
		err = runFollow(os.Args[2:])
	case "open":
		err = runOpen()
	case "stop":
		err = runStop()
	case "local-hub": // started by tailbee run
		if err = serve(&localHub{background: true}); errors.Is(err, errAlreadyRunning) {
			err = nil
		}
	case "help", "--help", "-h":
		fmt.Print(usage)
	default:
		err = unknownCommand(cmd)
	}
	var code exitCode
	if errors.As(err, &code) {
		os.Exit(int(code))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "tailbee:", err)
		os.Exit(1)
	}
}

// plain is `tailbee` without a command: Tailbee on your own computer when a person types it
// in a terminal, a server everywhere else (Docker, systemd, a process manager).
func plain() error {
	piped := false
	if fi, err := os.Stdin.Stat(); err == nil {
		piped = fi.Mode()&os.ModeNamedPipe != 0
	}
	_, existing := os.Stat(filepath.Join("data", "meta.db")) // a hub that was run here before
	switch {
	case configured(), existing == nil:
		return serve(nil)
	case piped && (isTerminal(os.Stdout) || isTerminal(os.Stderr)):
		return runPipe(nil)
	case isTerminal(os.Stdin) && isTerminal(os.Stdout):
		return runLocal()
	}
	return serve(nil)
}

// loadEnvFile sets KEY=VALUE pairs from path that are not already in the environment.
func loadEnvFile(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.HasPrefix(line, "#") || os.Getenv(k) != "" {
			continue
		}
		if uq, err := strconv.Unquote(v); err == nil && strings.HasPrefix(v, `"`) {
			v = uq
		}
		_ = os.Setenv(k, v)
	}
}

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func printOpenAPI() error {
	b, err := json.MarshalIndent(api.Spec(), "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Println(string(b))
	return err
}

// healthcheck lets the distroless image run a HEALTHCHECK without curl.
func healthcheck() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		return err
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	c := http.Client{Timeout: 3 * time.Second}
	scheme := "http"
	if cfg.TLS.Domain != "" || cfg.TLS.CertFile != "" || cfg.TLS.SelfSigned {
		// Our own certificate on loopback: the name won't match 127.0.0.1, and that's fine here.
		scheme = "https"
		c.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}} //nolint:gosec // local health probe
	}
	resp, err := c.Get(scheme + "://" + net.JoinHostPort(host, port) + "/healthz")
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}

// authConfig maps the file/env configuration onto the auth service's.
func authConfig(cfg config.Config) auth.Config {
	c := auth.Config{
		Mode: cfg.Auth.Mode, SessionTTL: time.Duration(cfg.Auth.SessionTTL),
		AdminUser: cfg.Auth.AdminUser, AdminPassword: cfg.Auth.AdminPassword, SetupToken: cfg.Auth.SetupCode,
		MetricsPublic: cfg.Auth.MetricsPublic, SecureCookie: cfg.Auth.SecureCookie,
		Proxy: auth.ProxyConfig{Header: cfg.Auth.Proxy.Header, Trusted: cfg.Auth.TrustedProxies, DefaultRole: cfg.Auth.Proxy.DefaultRole, Admins: cfg.Auth.Proxy.Admins},
	}
	if cfg.Sandbox.Enabled {
		// The shared demo account is the bootstrap admin, so there is never a setup page,
		// and every visitor gets a session of their own.
		c.AdminUser, c.AdminPassword, c.MaxSessions = cfg.Sandbox.User, cfg.Sandbox.Password, sandbox.MaxSessions
	}
	return c
}

// resetPassword recovers access: a new random password for the user, who becomes an
// enabled admin again, signed out everywhere. Safe to run while the server is up.
func resetPassword(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: tailbee reset-password USERNAME")
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	store, err := sqlite.Open(cfg.DataDir, log)
	if err != nil {
		return err
	}
	defer store.Close()
	svc, err := auth.New(authConfig(cfg), store, log)
	if err != nil {
		return err
	}
	ctx := context.Background()
	pw := auth.RandomPassword()
	u, err := store.UserByName(ctx, args[0])
	if errors.Is(err, storage.ErrNotFound) {
		if u, err = svc.CreateUser(ctx, args[0], pw, storage.RoleAdmin); err != nil {
			return err
		}
		fmt.Printf("created admin %q with password: %s\n", u.Username, pw)
		return nil
	}
	if err != nil {
		return err
	}
	role, disabled := storage.RoleAdmin, false
	if _, err := svc.UpdateUser(ctx, u.ID, &role, &disabled); err != nil {
		return err
	}
	if err := svc.SetPassword(ctx, u.ID, pw); err != nil {
		return err
	}
	fmt.Printf("new password for %q: %s\n(signed out everywhere; change it under Settings → Account)\n", u.Username, pw)
	return nil
}

func newLogger(cfg config.Config) *slog.Logger {
	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		level = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: level}
	if strings.EqualFold(cfg.LogFormat, "json") {
		return slog.New(slog.NewJSONHandler(os.Stderr, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stderr, opts))
}

func retentionPolicy(cfg config.Config) storage.RetentionPolicy {
	p := storage.RetentionPolicy{MaxAge: time.Duration(cfg.Retention.MaxAge), MaxBytes: int64(cfg.Retention.MaxSize)}
	for _, r := range cfg.Retention.Rules {
		p.Rules = append(p.Rules, storage.RetentionRule{Container: r.Container, Label: r.Label, MaxAge: time.Duration(r.MaxAge)})
	}
	return p
}

// serve runs the hub; local is set for the one on someone's own computer.
func serve(local *localHub) error {
	var cfg config.Config
	var err error
	if local != nil {
		cfg, err = local.prepare()
		if local.unlock != nil {
			defer local.unlock()
		}
	} else {
		cfg, err = config.Load(os.Getenv)
	}
	if err != nil {
		return err
	}
	log := newLogger(cfg)
	if local != nil && !local.background {
		// The terminal gets a short banner instead; details go to a file.
		f, err := os.OpenFile(filepath.Join(localHome(), "hub.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return err
		}
		defer f.Close()
		log = slog.New(slog.NewTextHandler(f, nil))
	}
	slog.SetDefault(log)
	started := time.Now()

	// Bind first so a port conflict fails fast, before any background work starts.
	var ln net.Listener
	if local != nil {
		ln, err = local.listen()
	} else {
		ln, err = net.Listen("tcp", cfg.Addr)
	}
	if err != nil {
		return portHelp(cfg.Addr, err)
	}
	// HTTPS on its own (automatic certificates, files or self-signed).
	tlsOpts := certs.Options{Domain: cfg.TLS.Domain, Email: cfg.TLS.Email, CertFile: cfg.TLS.CertFile, KeyFile: cfg.TLS.KeyFile,
		SelfSigned: cfg.TLS.SelfSigned, DataDir: cfg.DataDir, Directory: cfg.TLS.Directory, CAFile: cfg.TLS.CAFile}
	var tlsSrv *certs.Server
	var httpLn net.Listener
	if tlsOpts.Enabled() {
		if tlsSrv, err = certs.Setup(tlsOpts, log); err != nil {
			ln.Close()
			return err
		}
		if tlsSrv.HTTP != nil && cfg.TLS.HTTPAddr != "" {
			if httpLn, err = net.Listen("tcp", cfg.TLS.HTTPAddr); err != nil {
				ln.Close()
				return fmt.Errorf("plain-HTTP port for certificate challenges and redirects: %w", err)
			}
		}
	}
	store, err := sqlite.Open(cfg.DataDir, log)
	if err != nil {
		ln.Close()
		return err
	}
	defer store.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Alert channel credentials are encrypted at rest.
	key, keySrc, err := secrets.LoadKey(cfg.DataDir, cfg.SecretKey)
	if err != nil {
		return err
	}
	box, err := secrets.New(key)
	if err != nil {
		return err
	}
	if n, err := store.SetSecretBox(ctx, box); err != nil {
		return fmt.Errorf("encrypt alert channels: %w", err)
	} else if n > 0 {
		log.Info("secrets: encrypted existing alert channels", "count", n)
	}
	log.Debug("secrets: key loaded", "source", keySrc)

	authSvc, err := auth.New(authConfig(cfg), store, log)
	if err != nil {
		return err
	}
	if err := authSvc.Bootstrap(ctx); err != nil {
		return err
	}
	go authSvc.Start(ctx)

	// The public demo: one shared account, no outbound alerts, visitors' changes reset.
	var sb *sandbox.Sandbox
	if cfg.Sandbox.Enabled {
		if sb, err = sandbox.New(sandbox.Options{User: cfg.Sandbox.User, Password: cfg.Sandbox.Password, Reset: time.Duration(cfg.Sandbox.Reset)}, store, authSvc, log); err != nil {
			return err
		}
		if err := sb.Reset(ctx); err != nil {
			return fmt.Errorf("sandbox: %w", err)
		}
		go sb.Run(ctx)
		log.Warn("sandbox: running as a public demo; anyone can sign in", "user", cfg.Sandbox.User, "reset", time.Duration(cfg.Sandbox.Reset))
		if cfg.Docker.Enabled {
			log.Warn("sandbox: Docker discovery is on, so visitors will see this host's real container logs; set TAILBEE_DOCKER=false for a public demo")
		}
	}

	reg := registry.New()
	hub := ingest.NewHub()
	meter := ingest.NewMeter()
	pipe := ingest.NewPipeline(ingest.Config{}, store, hub, meter, log)

	// Intelligence: template mining, anomaly detection and alerting.
	tmpl, err := templates.NewService(ctx, store, templates.Config{})
	if err != nil {
		return fmt.Errorf("load templates: %w", err)
	}
	lookupContainer := func(id int64) *model.Container {
		if c := reg.Lookup(id); c != nil {
			return c
		}
		if c, ok := store.Source(id); ok {
			c.State = model.StateRemoved
			return &c
		}
		return nil
	}
	engine := anomaly.New(anomaly.Config{}, store, anomaly.Lookups{
		Container: lookupContainer,
		Template: func(id int64) (anomaly.TemplateInfo, bool) {
			t, ok := tmpl.Miner.Get(id)
			return anomaly.TemplateInfo{Text: t.Text(), Level: t.Level}, ok
		},
	}, log)
	engine.Restore(ctx)
	pipe.SetHooks(ingest.Hooks{
		Assign:  tmpl.Assign,
		Observe: []func([]model.Entry){engine.Observe},
		AfterWrite: func(ctx context.Context) {
			if err := tmpl.Persist(ctx); err != nil {
				log.Warn("templates: persist", "err", err)
			}
		},
	})
	scheme := "http"
	if tlsSrv != nil {
		scheme = "https"
	}
	publicURL := cfg.PublicURL
	if publicURL == "" {
		publicURL = scheme + "://" + displayAddr(ln.Addr())
	}
	sender := alerts.NewSender()
	if cfg.Sandbox.Enabled {
		sender.Disabled = sandbox.DeliveryDisabled
	}
	alertMgr := alerts.NewManager(store, sender, publicURL, log)
	engine.Subscribe(func(n anomaly.Notification) { go alertMgr.OnAnomaly(n) })
	go engine.Start(ctx)
	go alertMgr.Start(ctx)

	// The pipeline outlives producers so it can drain on shutdown.
	pipeCtx, stopPipe := context.WithCancel(context.Background())
	pipeDone := make(chan struct{})
	go func() { pipe.Run(pipeCtx); close(pipeDone) }()

	// Agents on other hosts feed the same registry, pipeline and engine.
	fleetHub := fleet.NewHub(store, reg, pipe, engine, log)
	usage := stats.New() // live CPU/memory of every container (memory only)
	fleetHub.Usage = usage

	deps := api.Deps{Version: version, Store: store, Registry: reg, Hub: hub, Meter: meter, Retention: retentionPolicy(cfg), Log: log,
		Intel: store, Templates: tmpl, Engine: engine, Alerts: alertMgr, Auth: authSvc, Sandbox: sb,
		Fleet: fleetHub, PublicURL: cfg.PublicURL, Image: image(), Usage: usage}
	if tlsSrv != nil {
		deps.TLSFingerprint, deps.TLSPin = tlsSrv.Fingerprint, tlsSrv.PublicKeyPin
	}
	fleetHub.PublicURL, fleetHub.Image, fleetHub.Fingerprint = cfg.PublicURL, image(), deps.TLSFingerprint
	if tlsSrv != nil {
		fleetHub.Pin = tlsSrv.PublicKeyPin
	}
	// Agents install from, and update to, this hub's own build (plus any in agent-bin/).
	self, _ := os.Executable()
	fleetHub.Dist = &fleet.Dist{Self: self, Version: version, Dir: filepath.Join(cfg.DataDir, "agent-bin")}
	fleetHub.Updates = cfg.AgentUpdates

	var watcherDone chan struct{}
	if cfg.Docker.Enabled {
		self, _ := os.Hostname() // the short container ID when running in Docker
		sink := &docker.LocalSink{Registry: reg, Store: store, Pipe: pipe, Events: engine, Usage: usage}
		opts := docker.Options{Host: cfg.Docker.Host, Backfill: cfg.Docker.Backfill, IgnoreLabel: cfg.Docker.IgnoreLabel, SelfID: self}
		if cfg.Docker.Stats {
			opts.StatsEvery = fleet.StatsInterval
		}
		w, err := docker.New(opts, sink, log)
		if err != nil {
			log.Warn("docker: client init failed; live discovery disabled", "err", err)
		} else {
			deps.DockerStatus = func() *docker.Status { s := w.Status(); return &s }
			watcherDone = make(chan struct{})
			go func() { w.Run(ctx); close(watcherDone) }()
		}
	}

	if cfg.Vercel.Token != "" {
		vc := &vercel.Collector{Client: &vercel.Client{Token: cfg.Vercel.Token, Team: cfg.Vercel.Team, Base: cfg.Vercel.APIURL, HTTP: &http.Client{}},
			Sink: &docker.LocalSink{Registry: reg, Store: store, Pipe: pipe, Events: engine}, Projects: cfg.Vercel.Projects, Log: log}
		go vc.Run(ctx)
	}

	// Log files and PM2 apps on this machine.
	var fileSrc *files.Collector
	pm2Home := ""
	if cfg.PM2 {
		pm2Home = files.DefaultPM2Home()
	}
	filesDone := make(chan struct{})
	if len(cfg.Files) > 0 || pm2Home != "" {
		fileSrc = &files.Collector{Globs: cfg.Files, PM2Home: pm2Home, Host: localName(), StateDir: cfg.DataDir, Log: log,
			Sink: &docker.LocalSink{Registry: reg, Store: store, Pipe: pipe, Events: engine}}
		go func() { fileSrc.Run(ctx); close(filesDone) }()
	} else {
		close(filesDone)
	}

	dm := demo.New(demo.Options{Period: time.Duration(cfg.Demo.Period), Backfill: time.Duration(cfg.Demo.Backfill)}, reg, store, pipe, log)
	dm.SetEventRecorder(engine)
	dm.SetUsageRecorder(usage)
	deps.Demo = dm
	if cfg.Demo.Enabled {
		if err := dm.Start(ctx); err != nil {
			log.Error("demo: start failed", "err", err)
		}
	}

	go maintenance(ctx, store, deps.Retention, log)

	handler := server.New(deps)
	if local != nil {
		local.auth, local.stop = authSvc, stop
		handler = local.handler(handler)
		fleetHub.Local = func(req fleet.LocalRequest) (fleet.LocalResponse, error) {
			resp := fleet.LocalResponse{Version: version, PID: os.Getpid(), Background: local.background, DataDir: cfg.DataDir, Docker: "off"}
			if deps.DockerStatus != nil {
				st := deps.DockerStatus()
				if resp.Docker = st.Error; !st.Connected && resp.Docker == "" {
					resp.Docker = "connecting"
				}
				resp.Containers = st.Readers
			}
			if fileSrc != nil {
				resp.Apps, _ = fileSrc.Counts()
			}
			switch req.Action {
			case "status":
			case "link":
				resp.Code = authSvc.NewLinkCode()
			case "stop":
				time.AfterFunc(100*time.Millisecond, stop) // after this answer is out
			default:
				return resp, fmt.Errorf("unknown action %q", req.Action)
			}
			return resp, nil
		}
		if err := fleet.ProvisionLocal(ctx, store, localFile(), publicURL, localName(), version); err != nil {
			ln.Close()
			stopPipe()
			return err
		}
		if local.background {
			go local.watchIdle(ctx)
		}
	}
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	var httpSrv *http.Server
	if tlsSrv != nil {
		srv.TLSConfig = tlsSrv.TLS
		if httpLn != nil {
			httpSrv = &http.Server{Handler: tlsSrv.HTTP, ReadHeaderTimeout: 10 * time.Second}
			go func() { _ = httpSrv.Serve(httpLn) }()
		}
	}
	log.Info("tailbee ready", "version", version, "addr", scheme+"://"+displayAddr(ln.Addr()), "url", publicURL, "tls", tlsOpts.Mode(), "data", cfg.DataDir,
		"docker", cfg.Docker.Enabled, "demo", cfg.Demo.Enabled, "auth", authSvc.Mode(), "startup", time.Since(started).Round(time.Millisecond))
	if code := authSvc.SetupCode(); code != "" {
		log.Warn("auth: no accounts yet — open Tailbee and create the admin account with this one-time setup code",
			"setup_code", code, "url", publicURL)
	}
	if authSvc.Mode() == auth.ModeNone {
		log.Warn("auth: authentication is disabled (TAILBEE_AUTH=none); anyone who can reach this port has full access")
	}

	serveErr := make(chan error, 1)
	go func() {
		if tlsSrv != nil {
			serveErr <- srv.ServeTLS(ln, "", "")
		} else {
			serveErr <- srv.Serve(ln)
		}
	}()

	if local != nil && !local.background {
		// A moment for Docker and PM2 to be found, so the banner can say what is there.
		for i := 0; i < 15 && deps.DockerStatus != nil && !deps.DockerStatus().Connected && deps.DockerStatus().Error == ""; i++ {
			time.Sleep(100 * time.Millisecond)
		}
		time.Sleep(200 * time.Millisecond)
		st, _ := fleetHub.Local(fleet.LocalRequest{Action: "status"})
		local.banner(publicURL, st)
	}

	select {
	case <-ctx.Done():
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server failed", "err", err)
		}
	}
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	if httpSrv != nil {
		_ = httpSrv.Shutdown(shutdownCtx)
	}
	stop()
	dm.Stop()
	if watcherDone != nil {
		<-watcherDone
	}
	<-filesDone
	stopPipe()
	<-pipeDone
	return nil
}

func displayAddr(a net.Addr) string {
	s := a.String()
	if strings.HasPrefix(s, "[::]") {
		return "localhost" + strings.TrimPrefix(s, "[::]")
	}
	if strings.HasPrefix(s, "0.0.0.0") {
		return "localhost" + strings.TrimPrefix(s, "0.0.0.0")
	}
	return s
}

// maintenance applies retention hourly and refreshes storage gauges.
func maintenance(ctx context.Context, store storage.Store, policy storage.RetentionPolicy, log *slog.Logger) {
	apply := func() {
		if err := store.ApplyRetention(ctx, policy, time.Now()); err != nil && ctx.Err() == nil {
			log.Error("retention failed", "err", err)
		}
	}
	apply()
	retention := time.NewTicker(time.Hour)
	defer retention.Stop()
	gauges := time.NewTicker(30 * time.Second)
	defer gauges.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-retention.C:
			apply()
		case <-gauges.C:
			if st, err := store.Stats(ctx); err == nil {
				metrics.StorageBytes.Set(float64(st.Bytes))
				if policy.MaxBytes > 0 && st.Bytes > policy.MaxBytes {
					apply()
				}
			}
		}
	}
}
