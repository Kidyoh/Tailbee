// Package setup is the engine behind `tailbee setup`: it works out the server's address,
// points DNS at it, creates the admin account and the configuration, and installs Tailbee
// as a service (systemd) or a Compose project, for a hub or an agent.
package setup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// PublicIPServices answer with the caller's public IPv4 address as plain text. Only asked
// during setup, when the person running it chose a public domain.
var PublicIPServices = []string{"https://api.ipify.org", "https://ipv4.icanhazip.com", "https://ifconfig.me/ip"}

// PublicIP returns this machine's public IPv4 address as seen from the internet.
func PublicIP(ctx context.Context, client *http.Client) (string, error) {
	if client == nil {
		client = &http.Client{Timeout: 6 * time.Second}
	}
	var lastErr error
	for _, u := range PublicIPServices {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		res, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(res.Body, 64))
		res.Body.Close()
		ip := net.ParseIP(strings.TrimSpace(string(b)))
		if res.StatusCode == http.StatusOK && ip != nil && ip.To4() != nil {
			return ip.String(), nil
		}
		lastErr = fmt.Errorf("%s answered %q", u, strings.TrimSpace(string(b)))
	}
	return "", fmt.Errorf("could not detect the public IP address: %w", lastErr)
}

// Resolver looks names up through public DNS (Cloudflare and Google), not the local cache,
// so a record that was just created or fixed is seen at once.
func Resolver() *net.Resolver {
	servers := []string{"1.1.1.1:53", "8.8.8.8:53"}
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		var err error
		for _, s := range servers {
			var c net.Conn
			if c, err = d.DialContext(ctx, network, s); err == nil {
				return c, nil
			}
		}
		return nil, err
	}}
}

// PointsTo reports whether name resolves to ip, and what it resolves to.
func PointsTo(ctx context.Context, r *net.Resolver, name, ip string) (bool, []string) {
	if r == nil {
		r = net.DefaultResolver
	}
	addrs, err := r.LookupHost(ctx, name)
	if err != nil {
		return false, nil
	}
	for _, a := range addrs {
		if a == ip {
			return true, addrs
		}
	}
	return false, addrs
}

// WaitFor polls until name resolves to ip, or the timeout passes.
func WaitFor(ctx context.Context, r *net.Resolver, name, ip string, timeout, every time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if ok, _ := PointsTo(ctx, r, name, ip); ok {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(every):
		}
	}
}

// DNSProvider creates or fixes the A record for a name.
type DNSProvider interface {
	Name() string
	EnsureA(ctx context.Context, name, ip string) (changed string, err error)
}

// Cloudflare manages records through Cloudflare's API with a scoped API token
// (Zone → DNS → Edit for the zone).
type Cloudflare struct {
	Token   string
	Proxied bool   // orange cloud; off by default so the server terminates TLS itself
	BaseURL string // for tests; default https://api.cloudflare.com/client/v4
	HTTP    *http.Client
}

func (c *Cloudflare) Name() string { return "Cloudflare" }

type cfResponse struct {
	Success bool                       `json:"success"`
	Errors  []struct{ Message string } `json:"errors"`
	Result  json.RawMessage            `json:"result"`
}

func (c *Cloudflare) do(ctx context.Context, method, path string, body, out any) error {
	base := c.BaseURL
	if base == "" {
		base = "https://api.cloudflare.com/client/v4"
	}
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var r cfResponse
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&r); err != nil {
		return fmt.Errorf("cloudflare: %s", res.Status)
	}
	if !r.Success {
		var msgs []string
		for _, e := range r.Errors {
			msgs = append(msgs, e.Message)
		}
		if len(msgs) == 0 {
			msgs = []string{res.Status}
		}
		return fmt.Errorf("cloudflare: %s", strings.Join(msgs, "; "))
	}
	if out != nil {
		return json.Unmarshal(r.Result, out)
	}
	return nil
}

// zone finds the zone holding name by trying each parent domain.
func (c *Cloudflare) zone(ctx context.Context, name string) (string, string, error) {
	labels := strings.Split(strings.TrimSuffix(name, "."), ".")
	for i := 0; i < len(labels)-1; i++ {
		candidate := strings.Join(labels[i:], ".")
		var zones []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if err := c.do(ctx, http.MethodGet, "/zones?name="+candidate, nil, &zones); err != nil {
			return "", "", err
		}
		if len(zones) > 0 {
			return zones[0].ID, zones[0].Name, nil
		}
	}
	return "", "", fmt.Errorf("no Cloudflare zone for %s is visible with this token (it needs Zone → DNS → Edit on that zone)", name)
}

// EnsureA creates the A record, or points an existing one at ip.
func (c *Cloudflare) EnsureA(ctx context.Context, name, ip string) (string, error) {
	if c.Token == "" {
		return "", errors.New("a Cloudflare API token is needed (Zone → DNS → Edit)")
	}
	zoneID, zoneName, err := c.zone(ctx, name)
	if err != nil {
		return "", err
	}
	var recs []struct {
		ID      string `json:"id"`
		Content string `json:"content"`
		Proxied bool   `json:"proxied"`
	}
	if err := c.do(ctx, http.MethodGet, "/zones/"+zoneID+"/dns_records?type=A&name="+name, nil, &recs); err != nil {
		return "", err
	}
	rec := map[string]any{"type": "A", "name": name, "content": ip, "ttl": 1, "proxied": c.Proxied, "comment": "Tailbee"}
	if len(recs) == 0 {
		if err := c.do(ctx, http.MethodPost, "/zones/"+zoneID+"/dns_records", rec, nil); err != nil {
			return "", err
		}
		return fmt.Sprintf("created A %s → %s in %s", name, ip, zoneName), nil
	}
	if recs[0].Content == ip && recs[0].Proxied == c.Proxied {
		return "", nil
	}
	if err := c.do(ctx, http.MethodPut, "/zones/"+zoneID+"/dns_records/"+recs[0].ID, rec, nil); err != nil {
		return "", err
	}
	return fmt.Sprintf("updated A %s: %s → %s", name, recs[0].Content, ip), nil
}
