// Package fleet connects remote hosts to a hub. Agents dial out to the hub over HTTPS and
// push batches of log lines, container changes and lifecycle events; the hub feeds them into
// the same pipeline as its own containers. Nothing listens on the agent side, so hosts behind
// NAT, proxies, tunnels or a Kubernetes ingress work as they are.
//
// The protocol, under /api/v1/agent:
//
//	POST enroll     join token + host facts → agent ID and secret
//	POST sources    register containers → hub source IDs and checkpoints
//	POST push       a gzip'd batch of lines, events and container updates
//	POST heartbeat  status every 15 s; the hub may ask the agent to re-register, or offer
//	                its own build when the agent runs another (self-update)
//	POST stats      resource usage every 5 s (docker stats) and the host's capacity
//	GET  download   an agent binary (join token or agent secret)
//	GET  install.sh the one-line installer (also at /join/{token})
//
// Every call but enroll carries "Authorization: Bearer tbee_agent_…".
package fleet

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"time"

	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/storage"
)

// ProtocolVersion is bumped on incompatible changes; the hub refuses other versions.
const ProtocolVersion = 1

const (
	// JoinPrefix starts every join token, AgentPrefix every agent secret.
	JoinPrefix  = "tbee_join_"
	AgentPrefix = "tbee_agent_"

	// HeartbeatEvery is how often agents report; a host is offline after OfflineAfter.
	HeartbeatEvery = 15 * time.Second
	OfflineAfter   = 45 * time.Second

	basePath = "/api/v1/agent/"
)

// Kinds of agents.
const (
	KindDocker     = "docker"
	KindKubernetes = "kubernetes"
)

// EnrollRequest is sent once per host (and again if its credentials are lost).
type EnrollRequest struct {
	Protocol  int    `json:"protocol"`
	Token     string `json:"token"`
	Name      string `json:"name"`
	MachineID string `json:"machineId"`
	Kind      string `json:"kind"`
	Version   string `json:"version"`
	OS        string `json:"os"`
}

// EnrollResponse carries the agent's own credential.
type EnrollResponse struct {
	AgentID int64  `json:"agentId"`
	Name    string `json:"name"`
	Secret  string `json:"secret"`
}

// SourcesRequest registers or refreshes containers.
type SourcesRequest struct {
	Containers []model.Container `json:"containers"`
}

// SourceAck tells the agent the hub's ID for a container and the newest line already stored
// for it, so a reinstalled agent resumes without gaps or duplicates.
type SourceAck struct {
	ID         string    `json:"id"`
	SourceID   int64     `json:"sourceId"`
	Checkpoint time.Time `json:"checkpoint"`
}

// SourcesResponse answers in the order of the request.
type SourcesResponse struct {
	Sources []SourceAck `json:"sources"`
}

// Line is one log line, compact on the wire.
type Line struct {
	Source int64  `json:"s"` // hub source ID
	TS     int64  `json:"t"` // Unix nanoseconds
	Stream uint8  `json:"o"` // 1 stdout, 2 stderr
	Text   string `json:"l"`
}

// PushRequest is one batch. Session and Seq let the hub drop a batch it already accepted
// when the agent resends after a lost response.
type PushRequest struct {
	Session string            `json:"session"`
	Seq     uint64            `json:"seq"`
	Lines   []Line            `json:"lines,omitempty"`
	Events  []storage.Event   `json:"events,omitempty"`
	Updates []model.Container `json:"updates,omitempty"`
}

// PushResponse acknowledges a batch. Unknown lists source IDs the hub does not recognise
// (it restarted, or the host was re-created): the agent re-registers and resends them.
type PushResponse struct {
	Accepted int     `json:"accepted"`
	Unknown  []int64 `json:"unknown,omitempty"`
}

// StatsInterval is how often agents sample and send resource usage.
const StatsInterval = 5 * time.Second

// SourceStats is one container's latest sample, by hub source ID.
type SourceStats struct {
	Source int64 `json:"s"`
	model.Stats
}

// StatsRequest carries the latest samples and the host's capacity.
type StatsRequest struct {
	Capacity *model.Capacity `json:"capacity,omitempty"`
	Samples  []SourceStats   `json:"samples"`
}

// Heartbeat reports the agent's state.
type Heartbeat struct {
	Version    string  `json:"version"`
	Containers int     `json:"containers"`
	Readers    int     `json:"readers"`
	Queue      int     `json:"queue" doc:"Lines waiting to be sent"`
	LagSeconds float64 `json:"lagSeconds" doc:"Age of the oldest unsent line"`
	Runtime    string  `json:"runtime" doc:"e.g. Docker 28.1.1"`
	Error      string  `json:"error,omitempty"`
	// Platform (os/arch) and SHA256 of the running build; AutoUpdate when the agent may
	// replace itself (binary installs; images update by pulling).
	Platform   string `json:"platform,omitempty"`
	SHA256     string `json:"sha256,omitempty"`
	AutoUpdate bool   `json:"autoUpdate,omitempty"`
}

// HeartbeatResponse lets the hub ask for a full re-registration, and offers an update
// when the agent runs a different build than the hub's.
type HeartbeatResponse struct {
	Resync bool    `json:"resync"`
	Update *Update `json:"update,omitempty"`
}

// Update is the hub's build for the agent's platform, fetched from GET download.
type Update struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// NewSecret returns a random credential with the given prefix, and its hash for storage.
func NewSecret(prefix string) (string, []byte) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	s := prefix + base64.RawURLEncoding.EncodeToString(b)
	return s, HashSecret(s)
}

// HashSecret is how join tokens and agent secrets are stored and looked up.
func HashSecret(s string) []byte {
	h := sha256.Sum256([]byte(strings.TrimSpace(s)))
	return h[:]
}
