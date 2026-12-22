package fleet

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/kidyoh/tailbee/internal/storage"
)

// KindLocal is the agent behind tailbee run on the hub's own computer. Every run shares its
// credentials, which the hub writes to a file only the user can read.
const KindLocal = "local"

const localPrefix = "local:"

// The local agent works behind someone's own command output, so it stays quiet.
var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

// LocalRequest asks a hub on this computer for something only its owner may have.
type LocalRequest struct {
	Action string `json:"action"` // link, status or stop
}

// LocalResponse answers it.
type LocalResponse struct {
	Code    string `json:"code,omitempty"` // one-time sign-in code
	Version string `json:"version"`
	PID     int    `json:"pid"`
	// Background is true for a hub that tailbee run started.
	Background bool   `json:"background"`
	Containers int    `json:"containers"`
	Apps       int    `json:"apps"`
	Docker     string `json:"docker,omitempty"` // why Docker isn't connected
	DataDir    string `json:"dataDir"`
}

func (h *Hub) localHandler(w http.ResponseWriter, r *http.Request, l *live) {
	if h.Local == nil || !strings.HasPrefix(l.agent.MachineID, localPrefix) {
		fail(w, http.StatusNotFound, "not a local hub")
		return
	}
	var req LocalRequest
	if err := decode(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	resp, err := h.Local(req)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	reply(w, resp)
}

// ProvisionLocal makes sure file holds working credentials for the local agent, pointing at
// hub. Existing ones are kept, so runs that outlive a hub restart carry on.
func ProvisionLocal(ctx context.Context, store Store, file, hub, name, version string) error {
	var st agentState
	if b, err := os.ReadFile(file); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	valid := false
	if st.Secret != "" {
		a, err := store.AgentBySecret(ctx, HashSecret(st.Secret))
		valid = err == nil && !a.Revoked && a.MachineID == localPrefix+name
		if err != nil && !errors.Is(err, storage.ErrNotFound) {
			return err
		}
	}
	if !valid {
		secret, hash := NewSecret(AgentPrefix)
		now := time.Now()
		a := &storage.Agent{Name: name, MachineID: localPrefix + name, Kind: KindLocal, Version: version, OS: runtime.GOOS + "/" + runtime.GOARCH,
			SecretHash: hash, CreatedAt: now, LastSeen: now, LastIP: "127.0.0.1"}
		if err := store.EnrollAgent(ctx, a); err != nil {
			return err
		}
		st = agentState{AgentID: a.ID, Name: name, MachineID: a.MachineID, Secret: secret}
	}
	st.Hub = hub
	b, _ := json.MarshalIndent(st, "", "  ")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

// LocalHub returns the address in a local hub's credentials file ("" when there is none).
func LocalHub(file string) string {
	var st agentState
	b, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(b, &st) != nil {
		return ""
	}
	return st.Hub
}

// LocalAgent connects to the local hub with the credentials in file.
func LocalAgent(file, version string) (*Agent, error) {
	hub := LocalHub(file)
	if hub == "" {
		return nil, errors.New("no hub is running on this computer")
	}
	return NewAgent(AgentConfig{Hub: hub, StateFile: file, Insecure: true, Version: version, Kind: KindLocal, FlushEvery: 100 * time.Millisecond,
		Retry: 100 * time.Millisecond, RetryMax: 500 * time.Millisecond}, discard)
}

// AskLocal sends the local hub a request.
func (a *Agent) AskLocal(ctx context.Context, action string) (LocalResponse, error) {
	var out LocalResponse
	a.mu.Lock()
	secret := a.st.Secret
	a.mu.Unlock()
	err := a.call(ctx, "/local", secret, LocalRequest{Action: action}, &out)
	return out, err
}
