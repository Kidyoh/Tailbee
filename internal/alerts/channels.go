// Package alerts evaluates alert rules and delivers notifications to channels (Slack,
// Microsoft Teams, Discord, Telegram, email, generic webhooks) with deduplication, cooldowns, grouping and
// quiet hours.
package alerts

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/smtp"
	"strings"
	"time"

	"github.com/kidyoh/tailbee/internal/storage"
)

// Message is one notification.
type Message struct {
	Title      string           `json:"title"`
	Body       string           `json:"body"`
	Severity   storage.Severity `json:"severity"`
	Status     string           `json:"status"` // firing | resolved | test
	URL        string           `json:"url,omitempty"`
	Value      float64          `json:"value"`
	TS         time.Time        `json:"ts"`
	Rule       string           `json:"rule,omitempty"`
	IncidentID int64            `json:"incidentId,omitempty"`
}

// ChannelSpec documents a channel type's configuration keys for the UI and validation.
type ChannelSpec struct {
	Type     string   `json:"type"`
	Label    string   `json:"label"`
	Required []string `json:"required"`
	Optional []string `json:"optional"`
	Secret   []string `json:"secret" doc:"Keys whose values are masked in API responses"`
}

// Specs lists supported channel types.
var Specs = []ChannelSpec{
	{Type: "slack", Label: "Slack", Required: []string{"webhook_url"}, Secret: []string{"webhook_url"}},
	{Type: "teams", Label: "Microsoft Teams", Required: []string{"webhook_url"}, Secret: []string{"webhook_url"}},
	{Type: "discord", Label: "Discord", Required: []string{"webhook_url"}, Secret: []string{"webhook_url"}},
	{Type: "telegram", Label: "Telegram", Required: []string{"bot_token", "chat_id"}, Optional: []string{"api_url"}, Secret: []string{"bot_token"}},
	{Type: "email", Label: "Email (SMTP)", Required: []string{"host", "port", "from", "to"}, Optional: []string{"username", "password", "tls"}, Secret: []string{"password"}},
	{Type: "webhook", Label: "Webhook", Required: []string{"url"}, Optional: []string{"secret", "header_name", "header_value"}, Secret: []string{"secret", "header_value"}},
}

// Spec returns the spec for a channel type.
func Spec(t string) (ChannelSpec, bool) {
	for _, s := range Specs {
		if s.Type == t {
			return s, true
		}
	}
	return ChannelSpec{}, false
}

// Validate checks that a channel has a known type and its required settings.
func Validate(c storage.Channel) error {
	spec, ok := Spec(c.Type)
	if !ok {
		return fmt.Errorf("unknown channel type %q", c.Type)
	}
	var missing []string
	for _, k := range spec.Required {
		if strings.TrimSpace(c.Config[k]) == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing %s", strings.Join(missing, ", "))
	}
	return nil
}

// MaskSecret is shown instead of secret values in API responses.
const MaskSecret = "••••••"

// Masked returns a copy of the channel with secrets hidden.
func Masked(c storage.Channel) storage.Channel {
	spec, _ := Spec(c.Type)
	cfg := make(map[string]string, len(c.Config))
	for k, v := range c.Config {
		cfg[k] = v
	}
	for _, k := range spec.Secret {
		if cfg[k] != "" {
			cfg[k] = MaskSecret
		}
	}
	c.Config = cfg
	return c
}

// Sender delivers messages.
type Sender struct {
	HTTP *http.Client
	// Dial is used for SMTP (overridable in tests).
	SMTPDial func(addr string) (net.Conn, error)
	// Disabled, when set, makes every delivery fail with this message instead of sending
	// anything (the public demo must not make outbound requests for visitors).
	Disabled string
}

// NewSender returns a sender with sane timeouts.
func NewSender() *Sender {
	return &Sender{HTTP: &http.Client{Timeout: 10 * time.Second}}
}

var severityColor = map[storage.Severity]int{
	storage.SeverityLow: 0x6b7280, storage.SeverityMedium: 0xf59e0b, storage.SeverityHigh: 0xef4444, storage.SeverityCritical: 0xb91c1c,
}

var severityEmoji = map[storage.Severity]string{
	storage.SeverityLow: "🔵", storage.SeverityMedium: "🟠", storage.SeverityHigh: "🔴", storage.SeverityCritical: "🚨",
}

func headline(m Message) string {
	prefix := severityEmoji[m.Severity]
	switch m.Status {
	case "resolved":
		prefix = "✅"
	case "test":
		prefix = "🧪"
	}
	return strings.TrimSpace(prefix + " " + m.Title)
}

// Send delivers m to channel c.
func (s *Sender) Send(ctx context.Context, c storage.Channel, m Message) error {
	if err := Validate(c); err != nil {
		return err
	}
	if s.Disabled != "" {
		return errors.New(s.Disabled)
	}
	cfg := c.Config
	switch c.Type {
	case "slack":
		text := "*" + headline(m) + "*\n" + m.Body
		if m.URL != "" {
			text += "\n<" + m.URL + "|Open in Tailbee>"
		}
		return s.postJSON(ctx, cfg["webhook_url"], map[string]any{"text": text}, nil)
	case "teams":
		return s.postJSON(ctx, cfg["webhook_url"], teamsCard(m), nil)
	case "discord":
		embed := map[string]any{"title": headline(m), "description": m.Body, "color": severityColor[m.Severity], "timestamp": m.TS.UTC().Format(time.RFC3339)}
		if m.URL != "" {
			embed["url"] = m.URL
		}
		return s.postJSON(ctx, cfg["webhook_url"], map[string]any{"username": "Tailbee", "embeds": []any{embed}}, nil)
	case "telegram":
		base := strings.TrimRight(cfg["api_url"], "/")
		if base == "" {
			base = "https://api.telegram.org"
		}
		text := "<b>" + html.EscapeString(headline(m)) + "</b>\n" + html.EscapeString(m.Body)
		if m.URL != "" {
			text += "\n<a href=\"" + html.EscapeString(m.URL) + "\">Open in Tailbee</a>"
		}
		return s.postJSON(ctx, base+"/bot"+cfg["bot_token"]+"/sendMessage",
			map[string]any{"chat_id": cfg["chat_id"], "text": text, "parse_mode": "HTML", "disable_web_page_preview": true}, nil)
	case "webhook":
		body, _ := json.Marshal(m)
		headers := map[string]string{}
		if secret := cfg["secret"]; secret != "" {
			mac := hmac.New(sha256.New, []byte(secret))
			mac.Write(body)
			headers["X-Tailbee-Signature"] = "sha256=" + hex.EncodeToString(mac.Sum(nil))
		}
		if cfg["header_name"] != "" {
			headers[cfg["header_name"]] = cfg["header_value"]
		}
		return s.post(ctx, cfg["url"], body, headers)
	case "email":
		return s.sendEmail(c, m)
	}
	return fmt.Errorf("unsupported channel type %q", c.Type)
}

var teamsColor = map[storage.Severity]string{
	storage.SeverityLow: "Default", storage.SeverityMedium: "Warning", storage.SeverityHigh: "Attention", storage.SeverityCritical: "Attention",
}

// teamsCard is an Adaptive Card message, what a Teams Workflow ("Post to a channel when a
// webhook request is received") expects; the retired Office 365 connectors accepted it too.
func teamsCard(m Message) map[string]any {
	color := teamsColor[m.Severity]
	switch m.Status {
	case "resolved":
		color = "Good"
	case "test":
		color = "Accent"
	}
	if color == "" {
		color = "Default"
	}
	body := []any{
		map[string]any{"type": "TextBlock", "text": headline(m), "weight": "Bolder", "size": "Medium", "color": color, "wrap": true},
	}
	if m.Body != "" {
		body = append(body, map[string]any{"type": "TextBlock", "text": m.Body, "wrap": true})
	}
	facts := []any{map[string]any{"title": "Status", "value": m.Status}}
	if m.Severity != "" {
		facts = append(facts, map[string]any{"title": "Severity", "value": string(m.Severity)})
	}
	if m.Rule != "" {
		facts = append(facts, map[string]any{"title": "Rule", "value": m.Rule})
	}
	if !m.TS.IsZero() {
		facts = append(facts, map[string]any{"title": "Time", "value": m.TS.UTC().Format("2006-01-02 15:04:05 UTC")})
	}
	body = append(body, map[string]any{"type": "FactSet", "facts": facts})
	card := map[string]any{
		"$schema": "http://adaptivecards.io/schemas/adaptive-card.json",
		"type":    "AdaptiveCard", "version": "1.4", "msteams": map[string]any{"width": "Full"}, "body": body,
	}
	if m.URL != "" {
		card["actions"] = []any{map[string]any{"type": "Action.OpenUrl", "title": "Open in Tailbee", "url": m.URL}}
	}
	return map[string]any{"type": "message", "attachments": []any{
		map[string]any{"contentType": "application/vnd.microsoft.card.adaptive", "content": card},
	}}
}

func (s *Sender) postJSON(ctx context.Context, url string, v any, headers map[string]string) error {
	body, _ := json.Marshal(v)
	return s.post(ctx, url, body, headers)
}

func (s *Sender) post(ctx context.Context, url string, body []byte, headers map[string]string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Tailbee-Alerts/1")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("%s returned %d: %s", hostOf(url), resp.StatusCode, strings.TrimSpace(string(snippet)))
	}
	return nil
}

func hostOf(u string) string {
	if i := strings.Index(u, "://"); i >= 0 {
		u = u[i+3:]
	}
	if i := strings.IndexAny(u, "/?"); i >= 0 {
		u = u[:i]
	}
	return u
}

func (s *Sender) sendEmail(c storage.Channel, m Message) error {
	cfg := c.Config
	addr := net.JoinHostPort(cfg["host"], cfg["port"])
	var to []string
	for _, t := range strings.Split(cfg["to"], ",") {
		if t = strings.TrimSpace(t); t != "" {
			to = append(to, t)
		}
	}
	if len(to) == 0 {
		return errors.New("no recipients")
	}
	body := m.Body
	if m.URL != "" {
		body += "\n\nOpen in Tailbee: " + m.URL
	}
	msg := "From: " + cfg["from"] + "\r\n" +
		"To: " + strings.Join(to, ", ") + "\r\n" +
		"Subject: [Tailbee] " + headline(m) + "\r\n" +
		"Date: " + m.TS.UTC().Format(time.RFC1123Z) + "\r\n" +
		"MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" +
		strings.ReplaceAll(body, "\n", "\r\n") + "\r\n"

	dial := s.SMTPDial
	if dial == nil {
		dial = func(a string) (net.Conn, error) { return net.DialTimeout("tcp", a, 10*time.Second) }
	}
	mode := strings.ToLower(cfg["tls"]) // starttls (default) | tls | none
	conn, err := dial(addr)
	if err != nil {
		return err
	}
	if mode == "tls" {
		conn = tls.Client(conn, &tls.Config{ServerName: cfg["host"]})
	}
	cl, err := smtp.NewClient(conn, cfg["host"])
	if err != nil {
		conn.Close()
		return err
	}
	defer cl.Close()
	if mode == "" || mode == "starttls" {
		if ok, _ := cl.Extension("STARTTLS"); ok {
			if err := cl.StartTLS(&tls.Config{ServerName: cfg["host"]}); err != nil {
				return err
			}
		}
	}
	if cfg["username"] != "" {
		if err := cl.Auth(smtp.PlainAuth("", cfg["username"], cfg["password"], cfg["host"])); err != nil {
			return err
		}
	}
	if err := cl.Mail(cfg["from"]); err != nil {
		return err
	}
	for _, t := range to {
		if err := cl.Rcpt(t); err != nil {
			return err
		}
	}
	w, err := cl.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return cl.Quit()
}
