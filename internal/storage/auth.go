package storage

import "time"

// Roles.
const (
	RoleAdmin  = "admin"
	RoleViewer = "viewer"
)

// User is a local account (also created on first sight for trusted-proxy users).
type User struct {
	ID           int64     `json:"id"`
	Username     string    `json:"username"`
	Role         string    `json:"role" enum:"admin,viewer"`
	PasswordHash string    `json:"-"`
	Disabled     bool      `json:"disabled"`
	CreatedAt    time.Time `json:"createdAt"`
	LastLogin    time.Time `json:"lastLogin"`
}

// Session is a browser login. Only a hash of the cookie value is stored.
type Session struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"userId"`
	Hash      []byte    `json:"-"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	LastSeen  time.Time `json:"lastSeen"`
	IP        string    `json:"ip"`
	UserAgent string    `json:"userAgent"`
}

// APIToken authenticates scripts and scrapers with a bearer token. Only a hash is stored.
type APIToken struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"userId"`
	Name      string    `json:"name"`
	Prefix    string    `json:"prefix" doc:"First characters of the token, to recognise it"`
	Hash      []byte    `json:"-"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt" doc:"Zero means no expiry"`
	LastUsed  time.Time `json:"lastUsed"`
}
