package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/moby/moby/client"

	"github.com/kidyoh/tailbee/internal/config"
	"github.com/kidyoh/tailbee/internal/fleet"
	"github.com/kidyoh/tailbee/internal/setup"
	"github.com/kidyoh/tailbee/internal/storage/sqlite"
	"github.com/kidyoh/tailbee/internal/vercel"
)

// localHealthURL is where this machine's hub answers health checks.
func localHealthURL(cfg config.Config) string {
	host, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		return ""
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	scheme := "http"
	if cfg.TLS.Domain != "" || cfg.TLS.CertFile != "" || cfg.TLS.SelfSigned {
		scheme = "https"
	}
	return scheme + "://" + net.JoinHostPort(host, port) + "/healthz"
}

func probe(url string, verify bool) (*http.Response, error) {
	c := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: !verify}}} //nolint:gosec // probing our own hub
	res, err := c.Get(url)
	if err == nil {
		res.Body.Close()
	}
	return res, err
}

// peerCert dials host:port and returns the certificate it serves, verified or not.
func peerCert(hostport, name string, verify bool) (*x509.Certificate, error) {
	d := &net.Dialer{Timeout: 5 * time.Second}
	conn, err := tls.DialWithDialer(d, "tcp", hostport, &tls.Config{ServerName: name, InsecureSkipVerify: !verify}) //nolint:gosec // inspecting our own hub
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	certs := conn.ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return nil, fmt.Errorf("no certificate")
	}
	return certs[0], nil
}

func publicURLOf(cfg config.Config) string {
	if cfg.PublicURL != "" {
		return strings.TrimRight(cfg.PublicURL, "/")
	}
	return strings.TrimSuffix(localHealthURL(cfg), "/healthz")
}

// runStatus prints a one-screen summary of this machine's hub.
func runStatus() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	u := newUI(true)
	pub := publicURLOf(cfg)
	if res, err := probe(localHealthURL(cfg), false); err == nil && res.StatusCode == http.StatusOK {
		u.ok("hub running · %s", pub)
	} else {
		u.fail("hub not answering on %s", localHealthURL(cfg))
	}
	switch {
	case cfg.TLS.Domain != "":
		if c, err := peerCert(net.JoinHostPort(cfg.TLS.Domain, "443"), cfg.TLS.Domain, true); err == nil {
			u.ok("certificate for %s valid until %s (%d days)", cfg.TLS.Domain, c.NotAfter.Format("2006-01-02"), int(time.Until(c.NotAfter).Hours()/24))
		} else {
			u.warn("certificate for %s: %v", cfg.TLS.Domain, err)
		}
	case cfg.TLS.SelfSigned:
		u.ok("HTTPS with a self-signed certificate")
	case cfg.TLS.CertFile != "":
		u.ok("HTTPS with %s", cfg.TLS.CertFile)
	default:
		u.info("plain HTTP%s", map[bool]string{true: " behind a proxy", false: ""}[strings.HasPrefix(pub, "https://")])
	}
	store, err := sqlite.Open(cfg.DataDir, quietLogger())
	if err != nil {
		return err
	}
	defer store.Close()
	ctx := context.Background()
	if st, err := store.Stats(ctx); err == nil {
		u.ok("storage %s · %d lines · data in %s", humanBytes(st.Bytes), st.Lines, cfg.DataDir)
	}
	agents, _ := store.Agents(ctx)
	online := 0
	for _, a := range agents {
		if !a.Revoked && time.Since(a.LastSeen) < fleet.OfflineAfter+30*time.Second {
			online++
		}
	}
	if len(agents) == 0 {
		u.info("no other hosts yet: tailbee hosts token")
	} else {
		u.ok("%d of %d hosts online", online, len(agents))
	}
	return nil
}

func humanBytes(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(b)/(1<<20))
	}
	return fmt.Sprintf("%d KB", b/1024)
}

// runDoctor checks what usually goes wrong and says how to fix it.
func runDoctor() error {
	u := newUI(true)
	problems := 0
	bad := func(format string, a ...any) { problems++; u.fail(format, a...) }

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		bad("configuration: %v", err)
		return fmt.Errorf("%d problem(s) found", problems)
	}
	u.ok("configuration loads (data in %s)", cfg.DataDir)

	// Disk.
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		bad("data directory %s: %v", cfg.DataDir, err)
	} else if f, err := os.CreateTemp(cfg.DataDir, ".doctor"); err != nil {
		bad("data directory %s is not writable: %v", cfg.DataDir, err)
	} else {
		f.Close()
		os.Remove(f.Name())
		var st syscall.Statfs_t
		if syscall.Statfs(cfg.DataDir, &st) == nil {
			free := int64(st.Bavail) * int64(st.Bsize)
			if free < 1<<30 {
				bad("only %s free next to the data directory; lower TAILBEE_RETENTION_SIZE or free space", humanBytes(free))
			} else {
				u.ok("%s free for logs", humanBytes(free))
			}
		}
	}

	// Docker.
	if cfg.Docker.Enabled {
		opts := []client.Opt{client.FromEnv}
		if cfg.Docker.Host != "" {
			opts = append(opts, client.WithHost(cfg.Docker.Host))
		}
		cli, err := client.New(opts...)
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_, err = cli.Ping(ctx, client.PingOptions{})
			cancel()
		}
		if err != nil {
			bad("Docker: %v. Mount /var/run/docker.sock, or add the user to the docker group", err)
		} else {
			u.ok("Docker reachable")
		}
	} else {
		u.info("Docker discovery off (TAILBEE_DOCKER=false)")
	}

	// The hub itself.
	if res, err := probe(localHealthURL(cfg), false); err != nil || res.StatusCode != http.StatusOK {
		bad("hub not answering on %s: start it (systemctl start tailbee, or docker compose up -d) and check its log", localHealthURL(cfg))
	} else {
		u.ok("hub answers on %s", localHealthURL(cfg))
	}

	// Public address, DNS and certificate.
	if d := cfg.TLS.Domain; d != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		ip, err := setup.PublicIP(ctx, nil)
		cancel()
		if err != nil {
			u.warn("could not detect this server's public IP: %v", err)
		} else if ok, got := setup.PointsTo(context.Background(), setup.Resolver(), d, ip); !ok {
			bad("%s resolves to %v, not this server (%s): add or fix its A record (tailbee setup can do it with Cloudflare)", d, got, ip)
		} else {
			u.ok("%s points to this server (%s)", d, ip)
		}
		if c, err := peerCert(net.JoinHostPort(d, "443"), d, true); err != nil {
			bad("HTTPS on %s: %v. Ports 80 and 443 must be open to the internet for the certificate", d, err)
		} else if left := time.Until(c.NotAfter); left < 14*24*time.Hour {
			bad("certificate for %s expires in %d days and should have renewed: check that port 80 is reachable", d, int(left.Hours()/24))
		} else {
			u.ok("certificate valid for %d more days", int(left.Hours()/24))
		}
	} else if pub := cfg.PublicURL; pub != "" {
		if pu, err := url.Parse(pub); err == nil {
			if res, err := probe(pub+"/healthz", true); err != nil || res.StatusCode != http.StatusOK {
				bad("%s is not reachable from here: check the reverse proxy in front of Tailbee (%v)", pu.Host, err)
			} else {
				u.ok("%s reachable", pub)
			}
		}
	}

	if cfg.Vercel.Token != "" {
		vc := &vercel.Client{Token: cfg.Vercel.Token, Team: cfg.Vercel.Team, Base: cfg.Vercel.APIURL, HTTP: &http.Client{Timeout: 10 * time.Second}}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if u2, err := vc.Me(ctx); err != nil {
			bad("Vercel token refused: %v (create one at vercel.com/account/tokens)", err)
		} else if ps, err := vc.Projects(ctx); err != nil {
			bad("Vercel: cannot list projects: %v (set TAILBEE_VERCEL_TEAM for a team's projects)", err)
		} else {
			u.ok("Vercel: signed in as %s, %d project(s) visible", u2.Username, len(ps))
		}
	}

	if cfg.Auth.Mode == "none" {
		bad("sign-in is off (TAILBEE_AUTH=none): anyone who reaches the port can read every log")
	}
	if cfg.Sandbox.Enabled && cfg.Docker.Enabled {
		bad("the public sandbox has Docker discovery on: visitors would see this host's real logs (set TAILBEE_DOCKER=false)")
	}
	if key := filepath.Join(cfg.DataDir, "secret.key"); cfg.SecretKey == "" {
		if _, err := os.Stat(key); err == nil {
			u.info("alert credentials are encrypted with %s: back it up with the data directory", key)
		}
	}

	if problems > 0 {
		return fmt.Errorf("%d problem(s) found", problems)
	}
	u.ok("no problems found")
	return nil
}
