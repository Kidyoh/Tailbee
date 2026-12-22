package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/kidyoh/tailbee/internal/auth"
	"github.com/kidyoh/tailbee/internal/config"
	"github.com/kidyoh/tailbee/internal/fleet"
)

// The local hub is Tailbee on your own computer: one per user, on a loopback address, with
// its data in ~/.tailbee. `tailbee` runs it in the foreground; `tailbee run` starts it in
// the background when none is running, so the page is still there after your app crashes.

// idleStop is when a background hub with nothing to do and nobody looking stops.
const idleStop = time.Hour

func localHome() string {
	if d := os.Getenv("TAILBEE_HOME"); d != "" {
		return d
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "tailbee")
	}
	return filepath.Join(h, ".tailbee")
}

func localFile() string { return filepath.Join(localHome(), "local.json") }

func localName() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return "this-computer"
	}
	return strings.TrimSuffix(h, ".local")
}

// configured reports whether the environment sets a hub up explicitly (the image, systemd,
// compose): then plain `tailbee` is a server, as before.
func configured() bool {
	for _, k := range []string{"TAILBEE_CONFIG", "TAILBEE_ADDR", "TAILBEE_DATA_DIR", "TAILBEE_DOMAIN", "TAILBEE_PUBLIC_URL"} {
		if os.Getenv(k) != "" {
			return true
		}
	}
	return false
}

// isTerminal reports whether f is a terminal.
func isTerminal(f *os.File) bool { return term.IsTerminal(int(f.Fd())) }

// useLocalHub points status, doctor and friends at the local hub's data when nothing else
// is configured, instead of an empty ./data.
func useLocalHub() {
	if configured() {
		return
	}
	hub := fleet.LocalHub(localFile())
	u, err := url.Parse(hub)
	if hub == "" || err != nil {
		return
	}
	if _, err := os.Stat(filepath.Join("data", "meta.db")); err == nil {
		return
	}
	_ = os.Chdir(localHome()) // not the config.yaml of the project we happen to be in
	_ = os.Setenv("TAILBEE_DATA_DIR", filepath.Join(localHome(), "data"))
	_ = os.Setenv("TAILBEE_ADDR", u.Host)
}

// localHub is the state serve needs in local mode.
type localHub struct {
	background bool
	unlock     func()
	lastUse    atomic.Int64
	inFlight   atomic.Int64
	auth       *auth.Service
	stop       context.CancelFunc
}

var errAlreadyRunning = errors.New("already running")

// prepare locks ~/.tailbee, moves there (so a project's own config.yaml or data folder is
// never picked up) and adjusts the configuration.
func (l *localHub) prepare() (config.Config, error) {
	home := localHome()
	if err := os.MkdirAll(home, 0o700); err != nil {
		return config.Config{}, err
	}
	unlock, err := lockFile(filepath.Join(home, "lock"))
	if err != nil {
		return config.Config{}, errAlreadyRunning
	}
	l.unlock = unlock
	if err := os.Chdir(home); err != nil {
		return config.Config{}, err
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return cfg, err
	}
	cfg.DataDir = filepath.Join(home, "data")
	cfg.PM2 = cfg.PM2 || os.Getenv("TAILBEE_PM2") == ""
	if cfg.Auth.AdminPassword == "" {
		// Nobody needs to know it: the page is opened through one-time links. Whoever wants a
		// password sets one with tailbee reset-password.
		b := make([]byte, 24)
		if _, err := rand.Read(b); err != nil {
			return cfg, err
		}
		cfg.Auth.AdminPassword = hex.EncodeToString(b)
	}
	return cfg, nil
}

// listen takes the usual port, or the next free one: another app may own 7070.
func (l *localHub) listen() (net.Listener, error) {
	var err error
	for port := 7070; port < 7090; port++ {
		var ln net.Listener
		if ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
			return ln, nil
		}
	}
	return nil, err
}

// handler adds the one-time sign-in link, and notes activity for the idle stop.
func (l *localHub) handler(next http.Handler) http.Handler {
	l.lastUse.Store(time.Now().UnixNano())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.inFlight.Add(1)
		defer func() {
			l.inFlight.Add(-1)
			l.lastUse.Store(time.Now().UnixNano())
		}()
		if r.URL.Path != "/open" {
			next.ServeHTTP(w, r)
			return
		}
		to := r.URL.Query().Get("to")
		if !strings.HasPrefix(to, "/") || strings.HasPrefix(to, "//") || strings.ContainsAny(to, "\\\r\n") {
			to = "/"
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if sess, err := l.auth.RedeemLink(r.Context(), r.URL.Query().Get("code"), "127.0.0.1", r.UserAgent()); err == nil {
			c := l.auth.SessionCookie(sess, false)
			http.SetCookie(w, &c)
		}
		// A used or expired link still works for a browser that is already signed in.
		http.Redirect(w, r, to, http.StatusSeeOther)
	})
}

// watchIdle stops a forgotten background hub.
func (l *localHub) watchIdle(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if l.inFlight.Load() == 0 && time.Since(time.Unix(0, l.lastUse.Load())) > idleStop {
				l.stop()
				return
			}
		}
	}
}

func openURL(base, code, to string) string {
	u := base + "/open?code=" + url.QueryEscape(code)
	if to != "" {
		u += "&to=" + url.QueryEscape(to)
	}
	return u
}

// openBrowser opens u, and reports whether there is a browser to open here.
func openBrowser(u string) bool {
	if os.Getenv("TAILBEE_NO_BROWSER") != "" || os.Getenv("CI") != "" || os.Getenv("SSH_CONNECTION") != "" {
		return false
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return false
		}
		cmd = exec.Command("xdg-open", u)
	}
	if cmd.Start() != nil {
		return false
	}
	go func() { _ = cmd.Wait() }()
	return true
}

// dialLocal connects to a running local hub.
func dialLocal(ctx context.Context) (*fleet.Agent, fleet.LocalResponse, error) {
	ag, err := fleet.LocalAgent(localFile(), version)
	if err != nil {
		return nil, fleet.LocalResponse{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	st, err := ag.AskLocal(ctx, "status")
	return ag, st, err
}

// ensureLocal returns a connection to the local hub, starting one in the background first
// if none is running, or replacing one from another version of tailbee.
func ensureLocal(ctx context.Context) (*fleet.Agent, error) {
	ag, st, err := dialLocal(ctx)
	if err == nil {
		if st.Version == version || !st.Background {
			return ag, nil
		}
		_, _ = ag.AskLocal(ctx, "stop")
		for i := 0; i < 50 && err == nil; i++ {
			time.Sleep(100 * time.Millisecond)
			_, _, err = dialLocal(ctx)
		}
	}
	if err := startBackground(); err != nil {
		return nil, err
	}
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); {
		if ag, _, err = dialLocal(ctx); err == nil {
			return ag, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	return nil, fmt.Errorf("the background hub didn't start: see %s", filepath.Join(localHome(), "hub.log"))
}

func startBackground() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(localHome(), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(localHome(), "hub.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	cmd := exec.Command(self, "local-hub")
	cmd.Stdout, cmd.Stderr, cmd.Dir = f, f, localHome()
	cmd.SysProcAttr = detached()
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// runLocal is plain `tailbee` in a terminal.
func runLocal() error {
	if ag, st, err := dialLocal(context.Background()); err == nil {
		return showRunning(ag, st, "")
	}
	err := serve(&localHub{})
	if errors.Is(err, errAlreadyRunning) { // it was still starting
		for i := 0; i < 50; i++ {
			if ag, st, err := dialLocal(context.Background()); err == nil {
				return showRunning(ag, st, "")
			}
			time.Sleep(100 * time.Millisecond)
		}
		return fmt.Errorf("another tailbee is starting or stuck; stop it, or see %s", filepath.Join(localHome(), "hub.log"))
	}
	return err
}

func showRunning(ag *fleet.Agent, st fleet.LocalResponse, to string) error {
	u := newUI(true)
	link, err := ag.AskLocal(context.Background(), "link")
	if err != nil {
		return err
	}
	base := fleet.LocalHub(localFile())
	target := openURL(base, link.Code, to)
	if openBrowser(target) {
		u.ok("Tailbee is already running: opened %s", base)
	} else {
		u.ok("Tailbee is already running. Open this link (it signs you in, once):")
		fmt.Fprintln(u.out, "\n  "+target+"\n")
	}
	u.info("%s", watching(st))
	u.info("stop it with: tailbee stop")
	return nil
}

func plural(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}

func watching(st fleet.LocalResponse) string {
	var parts []string
	if st.Docker == "" {
		parts = append(parts, plural(st.Containers, "container"))
	}
	if st.Apps > 0 {
		parts = append(parts, plural(st.Apps, "PM2 app"))
	}
	if len(parts) == 0 {
		return "watching your tailbee run commands (Docker isn't running)"
	}
	return "watching " + strings.Join(parts, " and ")
}

// banner greets someone who just typed `tailbee`.
func (l *localHub) banner(base string, st fleet.LocalResponse) {
	u := newUI(true)
	link := openURL(base, l.auth.NewLinkCode(), "")
	row := func(k, v string) { fmt.Fprintf(u.out, "  %s %s\n", u.paint("2", fmt.Sprintf("%-9s", k)), v) }
	fmt.Fprintf(u.out, "\n  %s %s\n\n", u.paint("1;33", "⬢ Tailbee"), u.paint("2", version))
	if openBrowser(link) {
		row("Open", u.paint("1", base)+u.paint("2", "  (opened in your browser)"))
	} else {
		row("Open", u.paint("1", link))
		row("", u.paint("2", "this link signs you in, once; tailbee open makes another"))
	}
	if os.Getenv("SSH_CONNECTION") != "" {
		_, port, _ := net.SplitHostPort(strings.TrimPrefix(base, "http://"))
		row("Remote?", fmt.Sprintf("this only answers on this machine. From yours: ssh -L %s:127.0.0.1:%s <this server>", port, port))
		row("", "or put it on a domain with HTTPS: sudo tailbee setup")
	}
	if st.Docker == "" {
		row("Docker", plural(st.Containers, "container"))
	} else {
		row("Docker", "not running "+u.paint("2", "(optional: it's picked up when it starts)"))
	}
	if st.Apps > 0 {
		row("PM2", plural(st.Apps, "app"))
	}
	row("Your app", u.paint("36", "tailbee run npm run dev")+u.paint("2", "  puts any command's logs here"))
	fmt.Fprintf(u.out, "\n  %s\n\n", u.paint("2", "Ctrl+C stops Tailbee. Logs are kept in "+st.DataDir))
}

func runOpen() error {
	ag, st, err := dialLocal(context.Background())
	if err != nil {
		if ag, err = ensureLocal(context.Background()); err != nil {
			return err
		}
		if st, err = ag.AskLocal(context.Background(), "status"); err != nil {
			return err
		}
	}
	return showRunning(ag, st, "")
}

func runStop() error {
	u := newUI(true)
	ag, _, err := dialLocal(context.Background())
	if err != nil {
		u.ok("Tailbee isn't running on this computer")
		return nil
	}
	if _, err := ag.AskLocal(context.Background(), "stop"); err != nil {
		return err
	}
	for i := 0; i < 100; i++ {
		if _, _, err := dialLocal(context.Background()); err != nil {
			u.ok("stopped; your logs are kept in %s", filepath.Join(localHome(), "data"))
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("it is taking long to stop; check again with tailbee status")
}

// portHelp turns "address already in use" into something to do.
func portHelp(addr string, err error) error {
	if !errors.Is(err, syscall.EADDRINUSE) {
		return err
	}
	_, port, _ := net.SplitHostPort(addr)
	return fmt.Errorf("port %s is already used by another program (or another tailbee)\n\n  use another port:   TAILBEE_ADDR=:7071 tailbee serve\n  see what has it:    lsof -i :%s\n  is it tailbee?      tailbee status", port, port)
}

var commands = []string{"serve", "run", "follow", "pipe", "open", "stop", "setup", "agent", "hosts", "status", "doctor", "reset-password", "openapi", "healthcheck", "version", "help"}

// unknownCommand suggests the closest command, or tailbee run for something runnable.
func unknownCommand(cmd string) error {
	best, dist := "", 3
	for _, c := range commands {
		if d := editDistance(cmd, c); d < dist {
			best, dist = c, d
		}
	}
	msg := fmt.Sprintf("there is no command %q", cmd)
	if best != "" {
		msg += fmt.Sprintf("; did you mean tailbee %s?", best)
	} else if _, err := exec.LookPath(cmd); err == nil {
		msg += fmt.Sprintf("; to run %s and collect its logs: tailbee run %s", cmd, strings.Join(os.Args[1:], " "))
	} else {
		msg += "; see tailbee help"
	}
	return errors.New(msg)
}

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

const usage = `Tailbee: logs that explain themselves.

On your computer
  tailbee                     open Tailbee: Docker, PM2 and your apps' logs in one place
  tailbee run <command>       run a command and collect its logs (tailbee run npm run dev)
  tailbee follow <files>      follow log files (tailbee follow 'logs/*.log')
  my-app | tailbee            or pipe anything in
  tailbee open | stop         open the page again, or stop the background hub

On a server
  tailbee setup               guided: admin, domain, HTTPS, service
  tailbee serve               run the hub yourself, from TAILBEE_* variables or config.yaml
  tailbee hosts token|add     connect more servers
  tailbee agent               send this server's containers to a hub
  tailbee status | doctor     is it healthy, and how to fix it if not
  tailbee reset-password USER new random password, printed once

Docs: https://github.com/kidyoh/tailbee
`
