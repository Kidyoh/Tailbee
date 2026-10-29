package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/kidyoh/tailbee/internal/auth"
	"github.com/kidyoh/tailbee/internal/setup"
)

// ---- terminal output ----

type ui struct {
	in    *bufio.Reader
	out   io.Writer
	tty   bool
	color bool
	yes   bool // non-interactive: take defaults, fail on missing answers
}

func newUI(yes bool) *ui {
	tty := term.IsTerminal(int(os.Stdin.Fd()))
	return &ui{in: bufio.NewReader(os.Stdin), out: os.Stdout, tty: tty, color: tty && os.Getenv("NO_COLOR") == "", yes: yes || !tty}
}

func (u *ui) paint(code, s string) string {
	if !u.color {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}
func (u *ui) ok(format string, a ...any) {
	fmt.Fprintln(u.out, u.paint("32", "✔"), fmt.Sprintf(format, a...))
}
func (u *ui) warn(format string, a ...any) {
	fmt.Fprintln(u.out, u.paint("33", "!"), fmt.Sprintf(format, a...))
}
func (u *ui) fail(format string, a ...any) {
	fmt.Fprintln(u.out, u.paint("31", "✗"), fmt.Sprintf(format, a...))
}
func (u *ui) info(format string, a ...any) {
	fmt.Fprintln(u.out, " ", u.paint("2", fmt.Sprintf(format, a...)))
}
func (u *ui) step(s string) { fmt.Fprintln(u.out, "\n"+u.paint("1", s)) }

// ask returns the flag value if set, else prompts (or takes def when non-interactive).
func (u *ui) ask(q, flagValue, def string) string {
	if flagValue != "" {
		return flagValue
	}
	if u.yes {
		return def
	}
	hint := ""
	if def != "" {
		hint = u.paint("2", " ["+def+"]")
	}
	fmt.Fprintf(u.out, "%s %s%s: ", u.paint("36", "?"), q, hint)
	line, _ := u.in.ReadString('\n')
	if line = strings.TrimSpace(line); line == "" {
		return def
	}
	return line
}

type choice struct{ value, label string }

func (u *ui) choose(q, flagValue string, opts []choice, def string) string {
	if flagValue != "" {
		for _, o := range opts {
			if o.value == flagValue {
				return flagValue
			}
		}
		u.warn("%q is not one of the options for %q; asking instead", flagValue, q)
	}
	if u.yes {
		return def
	}
	fmt.Fprintln(u.out, u.paint("36", "?"), q)
	defIdx := 1
	for i, o := range opts {
		if o.value == def {
			defIdx = i + 1
		}
		fmt.Fprintf(u.out, "  %s %s\n", u.paint("36", strconv.Itoa(i+1)+")"), o.label)
	}
	for {
		fmt.Fprintf(u.out, "  choose %s: ", u.paint("2", "["+strconv.Itoa(defIdx)+"]"))
		line, _ := u.in.ReadString('\n')
		line = strings.TrimSpace(line)
		if line == "" {
			return opts[defIdx-1].value
		}
		if n, err := strconv.Atoi(line); err == nil && n >= 1 && n <= len(opts) {
			return opts[n-1].value
		}
		for _, o := range opts {
			if strings.EqualFold(o.value, line) {
				return o.value
			}
		}
	}
}

func (u *ui) secret(q string) string {
	fmt.Fprintf(u.out, "%s %s: ", u.paint("36", "?"), q)
	if u.tty {
		b, _ := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(u.out)
		return string(b)
	}
	line, _ := u.in.ReadString('\n')
	return strings.TrimSpace(line)
}

func (u *ui) confirm(q string, def bool) bool {
	if u.yes {
		return def
	}
	d := "Y/n"
	if !def {
		d = "y/N"
	}
	fmt.Fprintf(u.out, "%s %s %s ", u.paint("36", "?"), q, u.paint("2", "["+d+"]"))
	line, _ := u.in.ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	case "n", "no":
		return false
	}
	return def
}

// ---- tailbee setup ----

const setupUsage = `usage: tailbee setup [flags]

Sets Tailbee up on this machine in a few questions: the admin account, the address
(your own domain with automatic HTTPS, a LAN address, or behind your reverse proxy), DNS,
and a service that starts on boot. Every question has a flag, so it also runs unattended:

  sudo tailbee setup --yes --domain logs.example.com --admin-password '…' --dns cloudflare
  sudo tailbee agent install --hub https://logs.example.com --token tbee_join_…

Flags:
`

type setupFlags struct {
	role, runtime, adminUser, adminPassword, address, domain, email, dns, cfToken string
	cfProxied                                                                     bool
	publicIP, publicURL, retention, retentionSize, dataDir, root, image           string
	port                                                                          int
	waitDNS                                                                       time.Duration
	yes, insecure                                                                 bool
	hub, token, name, fingerprint                                                 string
}

func parseSetupFlags(args []string, role string) (*setupFlags, error) {
	f := &setupFlags{role: role}
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, setupUsage); fs.PrintDefaults() }
	if role == "" {
		fs.StringVar(&f.role, "role", "", "hub (collects logs) or agent (sends this host's logs to a hub)")
	}
	fs.StringVar(&f.runtime, "runtime", "", "systemd, docker or none (default: systemd when available, else docker)")
	fs.BoolVar(&f.yes, "yes", false, "don't ask; use flags and defaults")
	fs.StringVar(&f.image, "image", image(), "container image for Docker installs")
	// hub
	fs.StringVar(&f.adminUser, "admin-user", "", "admin username (default admin)")
	fs.StringVar(&f.adminPassword, "admin-password", os.Getenv("TAILBEE_ADMIN_PASSWORD"), "admin password (TAILBEE_ADMIN_PASSWORD)")
	fs.StringVar(&f.address, "address", "", "domain (public HTTPS), self-signed (LAN HTTPS), proxy (behind your reverse proxy) or local")
	fs.StringVar(&f.domain, "domain", "", "public name, e.g. logs.example.com (implies --address domain)")
	fs.StringVar(&f.email, "email", "", "contact for Let's Encrypt (expiry notices)")
	fs.StringVar(&f.dns, "dns", "", "cloudflare (create the record), manual (show it and wait) or skip")
	fs.StringVar(&f.cfToken, "cloudflare-token", os.Getenv("CLOUDFLARE_API_TOKEN"), "Cloudflare API token with Zone → DNS → Edit (CLOUDFLARE_API_TOKEN)")
	fs.BoolVar(&f.cfProxied, "cloudflare-proxied", false, "proxy the record through Cloudflare (orange cloud)")
	fs.StringVar(&f.publicIP, "public-ip", "", "this server's public IPv4 address (default: detected)")
	fs.StringVar(&f.publicURL, "public-url", "", "address users open, for --address proxy (e.g. https://logs.example.com)")
	fs.IntVar(&f.port, "port", 0, "port to listen on (default 443 with a domain, else 7070)")
	fs.StringVar(&f.retention, "retention", "", "keep logs for, e.g. 7d")
	fs.StringVar(&f.retentionSize, "retention-size", "", "disk cap, e.g. 5GB")
	fs.StringVar(&f.dataDir, "data-dir", "", "data directory for --runtime none (default ./data)")
	fs.DurationVar(&f.waitDNS, "wait-dns", 5*time.Minute, "how long to wait for DNS to point here")
	fs.StringVar(&f.root, "root", "", "install under this directory instead of / (testing)")
	// agent
	fs.StringVar(&f.hub, "hub", os.Getenv("TAILBEE_HUB"), "agent: hub address")
	fs.StringVar(&f.token, "token", os.Getenv("TAILBEE_JOIN_TOKEN"), "agent: join token")
	fs.StringVar(&f.name, "name", "", "agent: host name shown on the hub")
	fs.StringVar(&f.fingerprint, "fingerprint", "", "agent: pin a self-signed hub certificate (sha256:…)")
	fs.BoolVar(&f.insecure, "insecure-http", false, "agent: allow a plain http:// hub (labs only)")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	if f.domain != "" && f.address == "" {
		f.address = "domain"
	}
	return f, nil
}

func runSetup(args []string, role string) error {
	f, err := parseSetupFlags(args, role)
	if err != nil {
		return err
	}
	u := newUI(f.yes)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	fmt.Fprintln(u.out, u.paint("1;35", "Tailbee setup")+u.paint("2", " · container logs that explain themselves"))
	f.role = u.choose("What should this machine be?", f.role, []choice{
		{"hub", "A hub: collects and stores logs, serves the web UI"},
		{"agent", "An agent: sends this host's container logs to an existing hub"},
	}, "hub")
	runtimes := []choice{{setup.RuntimeSystemd, "A systemd service (this binary)"}, {setup.RuntimeDocker, "A Docker container"}, {setup.RuntimeNone, "Only write the configuration"}}
	f.runtime = u.choose("How should it run?", f.runtime, runtimes, setup.DetectRuntime(f.root))
	if (f.runtime == setup.RuntimeSystemd || f.runtime == setup.RuntimeDocker) && os.Geteuid() != 0 && f.root == "" {
		u.warn("installing a service usually needs root: run it with sudo if this fails")
	}
	if f.role == "agent" {
		return setupAgent(ctx, u, f)
	}
	return setupHub(ctx, u, f)
}

func setupHub(ctx context.Context, u *ui, f *setupFlags) error {
	env := map[string]string{}

	u.step("1. Admin account")
	user := u.ask("Admin username", f.adminUser, "admin")
	pw := f.adminPassword
	for pw == "" {
		if u.yes {
			return errors.New("--admin-password (or TAILBEE_ADMIN_PASSWORD) is required with --yes")
		}
		pw = u.secret("Admin password (10+ characters)")
		if err := auth.ValidatePassword(pw); err != nil {
			u.fail("%v", err)
			pw = ""
			continue
		}
		if again := u.secret("Repeat it"); again != pw {
			u.fail("the two passwords differ")
			pw = ""
		}
	}
	if err := auth.ValidatePassword(pw); err != nil {
		return err
	}
	u.ok("admin %q", user)

	u.step("2. Address")
	f.address = u.choose("How will people reach it?", f.address, []choice{
		{"domain", "My own domain, with automatic HTTPS (Let's Encrypt)"},
		{"self-signed", "A LAN address, with a self-signed certificate (agents pin it)"},
		{"proxy", "Behind my reverse proxy (Caddy, nginx, Traefik…), which does HTTPS"},
		{"local", "Just this machine (http://localhost)"},
	}, "local")
	var ports []string
	port := f.port
	publicURL := ""
	switch f.address {
	case "domain":
		domain := strings.ToLower(strings.TrimSuffix(u.ask("Domain name (e.g. logs.example.com)", f.domain, ""), "."))
		if domain == "" || !strings.Contains(domain, ".") {
			return errors.New("a domain name such as logs.example.com is needed")
		}
		env["TAILBEE_DOMAIN"] = domain
		if email := u.ask("Email for certificate notices (optional)", f.email, ""); email != "" {
			env["TAILBEE_ACME_EMAIL"] = email
		}
		if port == 0 {
			port = 443
		}
		if port != 443 {
			env["TAILBEE_ADDR"] = ":" + strconv.Itoa(port)
		}
		ports = []string{fmt.Sprintf("%d:%d", port, port), "80:80"}
		publicURL = "https://" + domain
		if port != 443 {
			publicURL += ":" + strconv.Itoa(port)
		}
		if err := setupDNS(ctx, u, f, domain); err != nil {
			return err
		}
		checkPorts(u, port, 80)
	case "self-signed":
		env["TAILBEE_TLS_SELF_SIGNED"] = "true"
		if port == 0 {
			port = 7070
		}
		host := lanAddress()
		publicURL = fmt.Sprintf("https://%s:%d", host, port)
		env["TAILBEE_PUBLIC_URL"] = publicURL
		env["TAILBEE_ADDR"] = ":" + strconv.Itoa(port)
		ports = []string{fmt.Sprintf("%d:%d", port, port)}
	case "proxy":
		publicURL = strings.TrimRight(u.ask("Address users open (https://…)", f.publicURL, ""), "/")
		if !strings.HasPrefix(publicURL, "https://") {
			return errors.New("the public address should start with https://, which your proxy serves")
		}
		env["TAILBEE_PUBLIC_URL"] = publicURL
		env["TAILBEE_TRUSTED_PROXIES"] = "127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16"
		if port == 0 {
			port = 7070
		}
		env["TAILBEE_ADDR"] = "127.0.0.1:" + strconv.Itoa(port)
		if f.runtime == setup.RuntimeDocker {
			env["TAILBEE_ADDR"] = ":" + strconv.Itoa(port)
			ports = []string{fmt.Sprintf("127.0.0.1:%d:%d", port, port)}
		}
	default:
		if port == 0 {
			port = 7070
		}
		env["TAILBEE_ADDR"] = ":" + strconv.Itoa(port)
		ports = []string{fmt.Sprintf("%d:%d", port, port)}
		publicURL = fmt.Sprintf("http://localhost:%d", port)
	}

	u.step("3. Storage")
	if r := u.ask("Keep logs for", f.retention, "7d"); r != "7d" {
		env["TAILBEE_RETENTION"] = r
	}
	if r := u.ask("Disk cap", f.retentionSize, "5GB"); r != "5GB" {
		env["TAILBEE_RETENTION_SIZE"] = r
	}

	u.step("4. Install")
	bin, _ := os.Executable()
	dataDir := f.dataDir
	if dataDir == "" {
		dataDir, _ = filepath.Abs("data")
	}
	res, err := setup.InstallHub(ctx, setup.Hub{Runtime: f.runtime, Paths: setup.Paths{Root: f.root}, Binary: bin, Image: f.image,
		AdminUser: user, AdminPassword: pw, Env: env, Ports: ports, DataDir: dataDir}, setup.ExecRunner{})
	for _, p := range res.Files {
		u.ok("wrote %s", p)
	}
	for _, c := range res.Commands {
		u.ok("ran %s", c)
	}
	if err != nil {
		return err
	}
	if f.runtime == setup.RuntimeNone {
		u.step("Done")
		u.info("Start it with:  set -a; . %s; set +a; %s serve", filepath.Join(filepath.Dir(res.DataDir), "tailbee.env"), bin)
		return nil
	}

	u.step("5. Check")
	local := fmt.Sprintf("http://127.0.0.1:%d/healthz", port)
	if f.address == "domain" || f.address == "self-signed" {
		local = fmt.Sprintf("https://127.0.0.1:%d/healthz", port)
	}
	if !waitHealthy(ctx, local, 60*time.Second) {
		u.fail("Tailbee did not answer on %s; see %s", local, logsHint(f.runtime))
		return errors.New("installed, but not running: fix what its log says, then run tailbee setup again (it is safe to repeat)")
	}
	u.ok("Tailbee is running")
	if f.address == "domain" {
		if waitHealthy(ctx, publicURL+"/healthz", 90*time.Second) {
			u.ok("HTTPS works: certificate issued for %s", env["TAILBEE_DOMAIN"])
		} else {
			u.warn("%s isn't reachable over HTTPS yet: check that ports 80 and 443 are open to the internet (tailbee doctor helps)", publicURL)
		}
	}

	u.step("Ready")
	fmt.Fprintf(u.out, "  Open      %s   (sign in as %s)\n", u.paint("1;36", publicURL), user)
	fmt.Fprintf(u.out, "  Add hosts %s   (or Hosts → Add a host)\n", u.paint("1", "tailbee hosts token"))
	fmt.Fprintf(u.out, "  Check     %s · %s\n", u.paint("1", "tailbee status"), u.paint("1", "tailbee doctor"))
	return nil
}

func logsHint(runtime string) string {
	if runtime == setup.RuntimeDocker {
		return "docker logs tailbee"
	}
	return "journalctl -u tailbee -e"
}

// setupDNS makes the domain point at this server, or explains exactly what to do.
func setupDNS(ctx context.Context, u *ui, f *setupFlags, domain string) error {
	ip := f.publicIP
	if ip == "" {
		u.info("finding this server's public IP address (one request to %s)…", strings.TrimPrefix(setup.PublicIPServices[0], "https://"))
		var err error
		if ip, err = setup.PublicIP(ctx, nil); err != nil {
			u.warn("%v", err)
			ip = u.ask("Public IPv4 address of this server", "", "")
			if net.ParseIP(ip) == nil {
				return errors.New("a public IP address is needed to point the domain at this server")
			}
		}
	}
	u.ok("public IP %s", ip)
	r := setup.Resolver()
	if ok, _ := setup.PointsTo(ctx, r, domain, ip); ok {
		u.ok("%s already points here", domain)
		return nil
	}
	_, current := setup.PointsTo(ctx, r, domain, ip)
	if len(current) > 0 {
		u.warn("%s points to %s, not here", domain, strings.Join(current, ", "))
	} else {
		u.warn("%s doesn't resolve yet", domain)
	}
	def := "manual"
	if f.cfToken != "" {
		def = "cloudflare"
	}
	mode := u.choose("Fix DNS how?", f.dns, []choice{
		{"cloudflare", "Create the record with Cloudflare (needs an API token with Zone → DNS → Edit)"},
		{"manual", "I'll add the record myself; show me what to add"},
		{"skip", "Skip: I'll sort DNS out later"},
	}, def)
	switch mode {
	case "cloudflare":
		token := f.cfToken
		if token == "" && !u.yes {
			token = u.secret("Cloudflare API token")
		}
		msg, err := (&setup.Cloudflare{Token: token, Proxied: f.cfProxied}).EnsureA(ctx, domain, ip)
		if err != nil {
			return err
		}
		if msg != "" {
			u.ok("%s", msg)
		}
	case "manual":
		fmt.Fprintf(u.out, "\n  Add this record at your DNS provider:\n\n    %s  %s  %s\n\n", u.paint("1", domain), u.paint("2", "A"), u.paint("1", ip))
	default:
		u.warn("skipping DNS: HTTPS starts working once %s points to %s", domain, ip)
		return nil
	}
	u.info("waiting for %s to point to %s (up to %s)…", domain, ip, f.waitDNS)
	if setup.WaitFor(ctx, r, domain, ip, f.waitDNS, 5*time.Second) {
		u.ok("%s points here", domain)
	} else {
		u.warn("%s doesn't point here yet; DNS can take a while. HTTPS starts working once it does.", domain)
	}
	return nil
}

// checkPorts warns when another program already listens on the ports Tailbee needs.
func checkPorts(u *ui, ports ...int) {
	for _, p := range ports {
		l, err := net.Listen("tcp", ":"+strconv.Itoa(p))
		if err != nil {
			u.warn("port %d is in use (another web server?). Stop it, or choose \"Behind my reverse proxy\".", p)
			continue
		}
		l.Close()
	}
}

// lanAddress is this machine's first non-loopback IPv4 address.
func lanAddress() string {
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && !ipn.IP.IsLoopback() && ipn.IP.To4() != nil {
				return ipn.IP.String()
			}
		}
	}
	h, _ := os.Hostname()
	return h
}

func waitHealthy(ctx context.Context, url string, timeout time.Duration) bool {
	c := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: strings.Contains(url, "127.0.0.1")}}} //nolint:gosec // local probe
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if res, err := c.Get(url); err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return true
			}
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(time.Second):
		}
	}
	return false
}

func setupAgent(ctx context.Context, u *ui, f *setupFlags) error {
	u.step("1. Hub")
	hub := strings.TrimRight(u.ask("Hub address (https://…)", f.hub, ""), "/")
	if hub == "" {
		return errors.New("the hub address is needed (--hub)")
	}
	token := f.token
	if token == "" && !u.yes {
		token = u.secret("Join token (Hosts → Add a host on the hub)")
	}
	if token == "" {
		return errors.New("a join token is needed (--token)")
	}
	env := map[string]string{"TAILBEE_HUB": hub, "TAILBEE_JOIN_TOKEN": token}
	if name := u.ask("Name for this host on the hub", f.name, ""); name != "" {
		env["TAILBEE_AGENT_NAME"] = name
	}
	if f.fingerprint != "" {
		env["TAILBEE_FINGERPRINT"] = f.fingerprint
	}
	if strings.HasPrefix(hub, "http://") {
		if !f.insecure && !u.confirm("The hub is plain HTTP: the token and logs would cross the network unencrypted. Continue?", false) {
			return errors.New("use the hub's https:// address, or pass --insecure-http for a lab")
		}
		env["TAILBEE_INSECURE_HTTP"] = "true"
	}
	if f.runtime == setup.RuntimeNone {
		return errors.New("an agent needs systemd or docker to run as a service")
	}
	u.step("2. Install")
	bin, _ := os.Executable()
	res, err := setup.InstallAgent(ctx, setup.Agent{Runtime: f.runtime, Paths: setup.Paths{Root: f.root}, Binary: bin, Image: f.image, Env: env}, setup.ExecRunner{})
	for _, p := range res.Files {
		u.ok("wrote %s", p)
	}
	for _, c := range res.Commands {
		u.ok("ran %s", c)
	}
	if err != nil {
		return err
	}
	u.step("Ready")
	u.ok("the agent is starting; this host appears on the hub's Hosts page within a few seconds")
	if f.runtime == setup.RuntimeDocker {
		u.info("logs: docker logs -f tailbee-agent")
	} else {
		u.info("logs: journalctl -u tailbee-agent -f")
	}
	return nil
}
