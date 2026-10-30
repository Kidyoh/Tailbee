package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kidyoh/tailbee/internal/auth"
	"github.com/kidyoh/tailbee/internal/storage"
	"github.com/kidyoh/tailbee/internal/storage/sqlite"
)

// Runner runs a command (systemctl, docker). Tests record the calls instead.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

// ExecRunner runs commands for real.
type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// Runtimes Tailbee can be installed as.
const (
	RuntimeSystemd = "systemd"
	RuntimeDocker  = "docker"
	RuntimeNone    = "none" // write the configuration only
)

// DetectRuntime prefers systemd for a binary install by root, then Docker.
func DetectRuntime(root string) string {
	if os.Geteuid() == 0 || root != "" {
		if _, err := os.Stat("/run/systemd/system"); err == nil {
			return RuntimeSystemd
		}
	}
	if _, err := exec.LookPath("docker"); err == nil {
		return RuntimeDocker
	}
	return RuntimeNone
}

// Paths where things are installed (under Root, for tests).
type Paths struct{ Root string }

func (p Paths) join(parts ...string) string {
	return filepath.Join(append([]string{p.Root, "/"}, parts...)...)
}
func (p Paths) Binary() string             { return p.join("usr/local/bin/tailbee") }
func (p Paths) EnvFile(name string) string { return p.join("etc/tailbee", name+".env") }
func (p Paths) Unit(name string) string    { return p.join("etc/systemd/system", name+".service") }
func (p Paths) HubData() string            { return p.join("var/lib/tailbee") }
func (p Paths) ComposeDir() string         { return p.join("opt/tailbee") }

// Hub describes a hub installation.
type Hub struct {
	Runtime       string
	Paths         Paths
	Binary        string            // this executable, copied for systemd installs
	Image         string            // for Docker installs
	AdminUser     string            // created (or its password reset) in the data directory
	AdminPassword string            //
	Env           map[string]string // TAILBEE_* settings
	Ports         []string          // published ports for Docker, e.g. "443:443"
	DataDir       string            // RuntimeNone only: where to create the account
}

// Agent describes an agent installation.
type Agent struct {
	Runtime string
	Paths   Paths
	Binary  string
	Image   string
	Env     map[string]string // TAILBEE_HUB, TAILBEE_JOIN_TOKEN, …
}

// Result lists what was done, for the summary.
type Result struct {
	Files    []string
	Commands []string
	DataDir  string
}

func writeFile(res *Result, path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, data, mode); err != nil {
		return err
	}
	res.Files = append(res.Files, path)
	return nil
}

func envFile(env map[string]string) []byte {
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("# Written by `tailbee setup`. Every setting: https://tailbee.uk/docs/configuration\n")
	for _, k := range keys {
		v := env[k]
		if strings.ContainsAny(v, " \t\"'$#\\") {
			v = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v) + `"`
		}
		fmt.Fprintf(&b, "%s=%s\n", k, v)
	}
	return []byte(b.String())
}

// CreateAdmin creates the admin account in a data directory, or resets its password and
// makes it an enabled admin if it exists. The server need not be running.
func CreateAdmin(ctx context.Context, dataDir, user, password string) error {
	if err := auth.ValidatePassword(password); err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	store, err := sqlite.Open(dataDir, quietLog())
	if err != nil {
		return err
	}
	defer store.Close()
	svc, err := auth.New(auth.Config{}, store, quietLog())
	if err != nil {
		return err
	}
	u, err := store.UserByName(ctx, user)
	if errors.Is(err, storage.ErrNotFound) {
		_, err = svc.CreateUser(ctx, user, password, storage.RoleAdmin)
		return err
	}
	if err != nil {
		return err
	}
	role, enabled := storage.RoleAdmin, false
	if _, err := svc.UpdateUser(ctx, u.ID, &role, &enabled); err != nil {
		return err
	}
	return svc.SetPassword(ctx, u.ID, password)
}

func copyBinary(src, dst string) error {
	if src == "" {
		return errors.New("cannot find the tailbee binary to install")
	}
	if a, err := filepath.EvalSymlinks(src); err == nil {
		src = a
	}
	if b, err := filepath.EvalSymlinks(dst); err == nil && b == src {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

const hubUnit = `[Unit]
Description=Tailbee hub: container log intelligence
Documentation=https://tailbee.uk/docs
After=network-online.target docker.service
Wants=network-online.target

[Service]
EnvironmentFile=%s
ExecStart=%s serve
Restart=always
RestartSec=3
# Reads the Docker socket and binds ports 80/443, so it runs as root; everything else is
# locked down.
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
ReadWritePaths=%s
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
`

const agentUnit = `[Unit]
Description=Tailbee agent: ships this host's container logs to a hub
Documentation=https://tailbee.uk/docs/fleet
After=network-online.target docker.service
Wants=network-online.target

[Service]
EnvironmentFile=%s
ExecStart=%s agent
Restart=always
RestartSec=5
StateDirectory=tailbee-agent
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true

[Install]
WantedBy=multi-user.target
`

// InstallHub creates the account and configuration and starts the hub.
func InstallHub(ctx context.Context, h Hub, r Runner) (Result, error) {
	var res Result
	env := map[string]string{}
	for k, v := range h.Env {
		env[k] = v
	}
	switch h.Runtime {
	case RuntimeSystemd:
		res.DataDir = h.Paths.HubData()
		env["TAILBEE_DATA_DIR"] = "/var/lib/tailbee"
		if err := CreateAdmin(ctx, res.DataDir, h.AdminUser, h.AdminPassword); err != nil {
			return res, fmt.Errorf("admin account: %w", err)
		}
		if err := copyBinary(h.Binary, h.Paths.Binary()); err != nil {
			return res, fmt.Errorf("install the binary: %w", err)
		}
		res.Files = append(res.Files, h.Paths.Binary())
		if err := writeFile(&res, h.Paths.EnvFile("tailbee"), envFile(env), 0o600); err != nil {
			return res, err
		}
		unit := fmt.Sprintf(hubUnit, "/etc/tailbee/tailbee.env", "/usr/local/bin/tailbee", "/var/lib/tailbee")
		if err := writeFile(&res, h.Paths.Unit("tailbee"), []byte(unit), 0o644); err != nil {
			return res, err
		}
		for _, args := range [][]string{{"daemon-reload"}, {"enable", "tailbee"}, {"restart", "tailbee"}} {
			res.Commands = append(res.Commands, "systemctl "+strings.Join(args, " "))
			if _, err := r.Run(ctx, "systemctl", args...); err != nil {
				return res, err
			}
		}
	case RuntimeDocker:
		dir := h.Paths.ComposeDir()
		res.DataDir = filepath.Join(dir, "data")
		delete(env, "TAILBEE_DATA_DIR") // /data in the image
		if err := CreateAdmin(ctx, res.DataDir, h.AdminUser, h.AdminPassword); err != nil {
			return res, fmt.Errorf("admin account: %w", err)
		}
		if err := writeFile(&res, filepath.Join(dir, "tailbee.env"), envFile(env), 0o600); err != nil {
			return res, err
		}
		if err := writeFile(&res, filepath.Join(dir, "docker-compose.yml"), []byte(compose(h.Image, h.Ports)), 0o644); err != nil {
			return res, err
		}
		file := filepath.Join(dir, "docker-compose.yml")
		res.Commands = append(res.Commands, "docker compose -f "+file+" up -d")
		if _, err := r.Run(ctx, "docker", "compose", "-f", file, "up", "-d"); err != nil {
			return res, err
		}
	default:
		res.DataDir = h.DataDir
		if err := CreateAdmin(ctx, res.DataDir, h.AdminUser, h.AdminPassword); err != nil {
			return res, fmt.Errorf("admin account: %w", err)
		}
		env["TAILBEE_DATA_DIR"] = res.DataDir
		if err := writeFile(&res, filepath.Join(filepath.Dir(res.DataDir), "tailbee.env"), envFile(env), 0o600); err != nil {
			return res, err
		}
	}
	return res, nil
}

func compose(image string, ports []string) string {
	var b strings.Builder
	b.WriteString("# Written by `tailbee setup`. Start: docker compose up -d   Logs: docker compose logs -f\n")
	b.WriteString("services:\n  tailbee:\n")
	fmt.Fprintf(&b, "    image: %s\n    container_name: tailbee\n    restart: unless-stopped\n", image)
	if len(ports) > 0 {
		b.WriteString("    ports:\n")
		for _, p := range ports {
			fmt.Fprintf(&b, "      - %q\n", p)
		}
	}
	b.WriteString("    env_file: tailbee.env\n    volumes:\n      - /var/run/docker.sock:/var/run/docker.sock:ro\n      - ./data:/data\n")
	b.WriteString("    labels:\n      tailbee.ignore: \"true\"\n")
	return b.String()
}

// InstallAgent configures and starts an agent.
func InstallAgent(ctx context.Context, a Agent, r Runner) (Result, error) {
	var res Result
	switch a.Runtime {
	case RuntimeSystemd:
		if err := copyBinary(a.Binary, a.Paths.Binary()); err != nil {
			return res, fmt.Errorf("install the binary: %w", err)
		}
		res.Files = append(res.Files, a.Paths.Binary())
		// A binary install follows the hub's version (fleet.Agent self-updates into the
		// state directory, which the unit can write).
		env := map[string]string{"TAILBEE_AGENT_STATE": "/var/lib/tailbee-agent/state.json", "TAILBEE_AGENT_AUTO_UPDATE": "true"}
		for k, v := range a.Env {
			env[k] = v
		}
		if err := writeFile(&res, a.Paths.EnvFile("agent"), envFile(env), 0o600); err != nil {
			return res, err
		}
		unit := fmt.Sprintf(agentUnit, "/etc/tailbee/agent.env", "/usr/local/bin/tailbee")
		if err := writeFile(&res, a.Paths.Unit("tailbee-agent"), []byte(unit), 0o644); err != nil {
			return res, err
		}
		for _, args := range [][]string{{"daemon-reload"}, {"enable", "tailbee-agent"}, {"restart", "tailbee-agent"}} {
			res.Commands = append(res.Commands, "systemctl "+strings.Join(args, " "))
			if _, err := r.Run(ctx, "systemctl", args...); err != nil {
				return res, err
			}
		}
	case RuntimeDocker:
		_, _ = r.Run(ctx, "docker", "rm", "-f", "tailbee-agent") // replace an older one
		args := []string{"run", "-d", "--name", "tailbee-agent", "--restart", "unless-stopped",
			"-v", "/var/run/docker.sock:/var/run/docker.sock:ro", "-v", "tailbee-agent:/var/lib/tailbee-agent"}
		keys := make([]string, 0, len(a.Env))
		for k := range a.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			args = append(args, "-e", k+"="+a.Env[k])
		}
		args = append(args, a.Image, "agent")
		res.Commands = append(res.Commands, "docker "+strings.Join(redact(args), " "))
		if _, err := r.Run(ctx, "docker", args...); err != nil {
			return res, err
		}
	default:
		return res, errors.New("choose systemd or docker to install the agent")
	}
	return res, nil
}

// redact hides join tokens in what is printed.
func redact(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		if k, v, ok := strings.Cut(a, "="); ok && k == "TAILBEE_JOIN_TOKEN" && len(v) > 16 {
			a = k + "=" + v[:16] + "…"
		}
		out[i] = a
	}
	return out
}

func quietLog() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
