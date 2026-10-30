package main

import (
	"bufio"
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/kidyoh/tailbee/internal/api"
	"github.com/kidyoh/tailbee/internal/certs"
	"github.com/kidyoh/tailbee/internal/config"
	"github.com/kidyoh/tailbee/internal/fleet"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/query"
	"github.com/kidyoh/tailbee/internal/storage/sqlite"
)

const hostsUsage = `usage:
  tailbee hosts token [--name NAME] [--uses N] [--expires 24h] [--hub URL]
      Creates a join token and prints the commands that add a host.
  tailbee hosts add [--hub URL] [--token T] [-i KEY] [-p PORT] [user@]server …
      Installs the agent on servers over SSH (in parallel) and connects them.

Run them where the hub's data directory is (on a Docker hub:
docker exec tailbee /tailbee hosts token). "hosts add" needs ssh, so run it on a binary
install, or anywhere with --hub and a --token made for several hosts.
`

// runHosts manages hosts from the command line, for servers without a browser at hand.
func runHosts(args []string) error {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, hostsUsage)
		return errors.New("unknown hosts command")
	}
	switch args[0] {
	case "token":
		return runHostsToken(args[1:])
	case "add":
		return runHostsAdd(args[1:])
	}
	fmt.Fprint(os.Stderr, hostsUsage)
	return errors.New("unknown hosts command")
}

// hubPins returns a self-signed hub certificate's pins: the fingerprint agents check and the
// public-key pin curl checks.
func hubPins(cfg config.Config) (fingerprint, pin string) {
	if !cfg.TLS.SelfSigned {
		return "", ""
	}
	certPath, _ := certs.SelfSignedPaths(cfg.DataDir)
	b, err := os.ReadFile(certPath)
	if err != nil {
		return "", ""
	}
	blk, _ := pem.Decode(b)
	if blk == nil {
		return "", ""
	}
	c, err := x509.ParseCertificate(blk.Bytes)
	if err != nil {
		return "", ""
	}
	return certs.Fingerprint(c.Raw), certs.PublicKeyPin(c.RawSubjectPublicKeyInfo)
}

// newJoinToken creates a token in the local hub's data directory.
func newJoinToken(cfg config.Config, name string, uses int, ttl time.Duration) (string, storage.JoinToken, error) {
	store, err := sqlite.Open(cfg.DataDir, slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	if err != nil {
		return "", storage.JoinToken{}, fmt.Errorf("open the hub's data in %s: %w (run this on the hub, or pass --token)", cfg.DataDir, err)
	}
	defer store.Close()
	tok, info, err := fleet.NewHub(store, nil, nil, nil, nil).CreateJoinToken(context.Background(), name, uses, ttl)
	if err != nil {
		return "", storage.JoinToken{}, err
	}
	return tok, *info, nil
}

func runHostsToken(args []string) error {
	fs := flag.NewFlagSet("hosts token", flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, hostsUsage); fs.PrintDefaults() }
	name := fs.String("name", "", "a label for the token, e.g. the host it is for")
	uses := fs.Int("uses", 1, "how many hosts may join with it (0 = unlimited, for a Kubernetes DaemonSet)")
	expires := fs.String("expires", "24h", "expiry, e.g. 24h or 7d (0 = never)")
	hubURL := fs.String("hub", "", "the address agents will dial (default: TAILBEE_PUBLIC_URL)")
	if err := fs.Parse(args); err != nil {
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
	tok, info, err := newJoinToken(cfg, *name, *uses, ttl)
	if err != nil {
		return err
	}
	hub := strings.TrimRight(firstNonEmpty(*hubURL, cfg.PublicURL, "https://YOUR-HUB-ADDRESS"), "/")
	fp, pin := hubPins(cfg)
	cmds := api.JoinCommandsFor(hub, tok, image(), fp, pin)
	usesText := fmt.Sprintf("%d host(s)", info.UsesLeft)
	if info.UsesLeft < 0 {
		usesText = "any number of hosts"
	}
	expiry := "never expires"
	if !info.ExpiresAt.IsZero() {
		expiry = "expires " + info.ExpiresAt.Local().Format("2006-01-02 15:04")
	}
	fmt.Printf("Join token (shown once, for %s, %s):\n\n  %s\n\nOn each server (Linux, as root):\n\n  %s\n\nOr with Docker:\n\n%s\n", usesText, expiry, tok, cmds.OneLine, cmds.Docker)
	return nil
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// remoteInstall is what runs on each server over SSH: the one-line install (with wget
// when curl is missing and no certificate pin needs checking), as root directly or through
// passwordless sudo.
func remoteInstall(hub, token, pin, name string) string {
	env := ""
	if name != "" {
		env = "TAILBEE_AGENT_NAME=" + shellQuote(name) + " "
	}
	fetch := api.OneLineFetch(hub, token, pin)
	if pin == "" {
		fetch = fmt.Sprintf("{ if command -v curl >/dev/null 2>&1; then %s; else wget -qO- %s; fi; }", fetch, shellQuote(api.JoinURL(hub, token)))
	}
	return fmt.Sprintf(`set -e; if [ "$(id -u)" = 0 ]; then %s | %ssh; `+
		`elif sudo -n true 2>/dev/null; then %s | sudo %ssh; `+
		`else echo "needs root or passwordless sudo: connect as root@, or allow sudo without a password" >&2; exit 1; fi`, fetch, env, fetch, env)
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func runHostsAdd(args []string) error {
	fs := flag.NewFlagSet("hosts add", flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, hostsUsage); fs.PrintDefaults() }
	hubURL := fs.String("hub", "", "the address the servers reach the hub at (default: TAILBEE_PUBLIC_URL)")
	token := fs.String("token", "", "a join token for these servers (default: create one here, for exactly these servers, valid 1 hour)")
	pin := fs.String("pin", "", "curl public-key pin of a self-signed hub (default: read here)")
	identity := fs.String("i", "", "SSH private key (default: your SSH agent and config)")
	port := fs.Int("p", 0, "SSH port (default: 22 or your SSH config)")
	parallel := fs.Int("parallel", 8, "servers at a time")
	if err := fs.Parse(args); err != nil {
		return err
	}
	servers := fs.Args()
	if len(servers) == 0 {
		fs.Usage()
		return errors.New("name at least one server, e.g. tailbee hosts add root@10.0.0.5")
	}
	if _, err := exec.LookPath("ssh"); err != nil {
		return errors.New("ssh is not installed here; run this on a machine with ssh (passing --hub and --token), or use the one-line install on each server")
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	hub := strings.TrimRight(firstNonEmpty(*hubURL, cfg.PublicURL), "/")
	if hub == "" {
		return errors.New("the hub's address is unknown: pass --hub https://… (the address the servers can reach)")
	}
	if *token == "" {
		tok, _, err := newJoinToken(cfg, "ssh: "+strings.Join(servers, ", "), len(servers), time.Hour)
		if err != nil {
			return err
		}
		*token = tok
	}
	if *pin == "" {
		_, *pin = hubPins(cfg)
	}

	type result struct {
		server string
		err    error
	}
	results := make([]result, len(servers))
	sem := make(chan struct{}, max(1, *parallel))
	var wg sync.WaitGroup
	var outMu sync.Mutex
	width := 0
	for _, s := range servers {
		width = max(width, len(s))
	}
	for i, server := range servers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			sshArgs := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=15", "-o", "StrictHostKeyChecking=accept-new"}
			if *identity != "" {
				sshArgs = append(sshArgs, "-i", *identity)
			}
			if *port != 0 {
				sshArgs = append(sshArgs, "-p", fmt.Sprint(*port))
			}
			host := server
			if at := strings.LastIndex(host, "@"); at >= 0 {
				host = host[at+1:]
			}
			if net.ParseIP(strings.Trim(host, "[]")) != nil {
				host = "" // an address: let the agent use the server's own name
			}
			sshArgs = append(sshArgs, server, remoteInstall(hub, *token, *pin, host))
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, "ssh", sshArgs...)
			pr, pw := io.Pipe()
			cmd.Stdout, cmd.Stderr = pw, pw
			done := make(chan struct{})
			go func() {
				sc := bufio.NewScanner(pr)
				for sc.Scan() {
					outMu.Lock()
					fmt.Printf("%-*s │ %s\n", width, server, sc.Text())
					outMu.Unlock()
				}
				close(done)
			}()
			err := cmd.Run()
			pw.Close()
			<-done
			results[i] = result{server, err}
		}()
	}
	wg.Wait()
	failed := 0
	fmt.Println()
	for _, r := range results {
		if r.err != nil {
			failed++
			fmt.Printf("✗ %s: %v\n", r.server, r.err)
		} else {
			fmt.Printf("✔ %s joined\n", r.server)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d servers failed", failed, len(servers))
	}
	fmt.Println("\nThey appear on the Hosts page within a few seconds.")
	return nil
}
