package storage

import "time"

// Agent is a remote host that ships its containers' logs to this hub.
type Agent struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name" doc:"Host name, as shown on containers"`
	MachineID  string    `json:"machineId" doc:"Stable identity of the host (Docker engine ID, or cluster and node for Kubernetes)"`
	Kind       string    `json:"kind" enum:"docker,kubernetes,local"`
	Version    string    `json:"version"`
	OS         string    `json:"os"`
	SecretHash []byte    `json:"-"`
	TokenID    int64     `json:"tokenId" doc:"Join token it enrolled with"`
	CreatedAt  time.Time `json:"createdAt"`
	LastSeen   time.Time `json:"lastSeen"`
	LastIP     string    `json:"lastIp"`
	Revoked    bool      `json:"revoked"`
}

// JoinToken lets new hosts enroll. Only a hash of the token is stored.
type JoinToken struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Prefix    string    `json:"prefix" doc:"First characters of the token, to recognise it"`
	Hash      []byte    `json:"-"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt" doc:"Zero means no expiry"`
	UsesLeft  int       `json:"usesLeft" doc:"-1 means unlimited (e.g. a Kubernetes DaemonSet)"`
	Uses      int       `json:"uses"`
}
