package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/kidyoh/tailbee/internal/storage"
)

const fleetSchema = `
CREATE TABLE IF NOT EXISTS agents (
	id          INTEGER PRIMARY KEY,
	name        TEXT NOT NULL,
	machine_id  TEXT NOT NULL UNIQUE,
	kind        TEXT NOT NULL,
	version     TEXT NOT NULL DEFAULT '',
	os          TEXT NOT NULL DEFAULT '',
	secret_hash BLOB NOT NULL UNIQUE,
	token_id    INTEGER NOT NULL DEFAULT 0,
	created     INTEGER NOT NULL,
	last_seen   INTEGER NOT NULL DEFAULT 0,
	last_ip     TEXT NOT NULL DEFAULT '',
	revoked     INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS join_tokens (
	id        INTEGER PRIMARY KEY,
	name      TEXT NOT NULL,
	prefix    TEXT NOT NULL,
	hash      BLOB NOT NULL UNIQUE,
	created   INTEGER NOT NULL,
	expires   INTEGER NOT NULL DEFAULT 0,
	uses_left INTEGER NOT NULL DEFAULT -1,
	uses      INTEGER NOT NULL DEFAULT 0
);
`

const agentCols = `id, name, machine_id, kind, version, os, secret_hash, token_id, created, last_seen, last_ip, revoked`

func scanAgent(sc interface{ Scan(...any) error }) (storage.Agent, error) {
	var a storage.Agent
	var c, l int64
	var rev int
	err := sc.Scan(&a.ID, &a.Name, &a.MachineID, &a.Kind, &a.Version, &a.OS, &a.SecretHash, &a.TokenID, &c, &l, &a.LastIP, &rev)
	a.CreatedAt, a.LastSeen, a.Revoked = fromUnix(c), fromUnix(l), rev != 0
	return a, err
}

// EnrollAgent creates the agent for a machine, or re-enrolls an existing one with a new
// secret (a reinstalled host keeps its identity). A revoked machine stays revoked.
func (s *Store) EnrollAgent(ctx context.Context, a *storage.Agent) error {
	err := s.meta.QueryRowContext(ctx, `INSERT INTO agents(name, machine_id, kind, version, os, secret_hash, token_id, created, last_seen, last_ip)
		VALUES(?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(machine_id) DO UPDATE SET name=excluded.name, kind=excluded.kind, version=excluded.version, os=excluded.os,
		  secret_hash=excluded.secret_hash, token_id=excluded.token_id, last_seen=excluded.last_seen, last_ip=excluded.last_ip
		RETURNING id, created, revoked`,
		a.Name, a.MachineID, a.Kind, a.Version, a.OS, a.SecretHash, a.TokenID, a.CreatedAt.Unix(), a.LastSeen.Unix(), a.LastIP).
		Scan(&a.ID, new(int64), &a.Revoked)
	return err
}

func (s *Store) AgentBySecret(ctx context.Context, hash []byte) (*storage.Agent, error) {
	a, err := scanAgent(s.meta.QueryRowContext(ctx, `SELECT `+agentCols+` FROM agents WHERE secret_hash = ?`, hash))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, storage.ErrNotFound
	}
	return &a, err
}

func (s *Store) Agents(ctx context.Context) ([]storage.Agent, error) {
	rows, err := s.meta.QueryContext(ctx, `SELECT `+agentCols+` FROM agents ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []storage.Agent{}
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// TouchAgent records that an agent was heard from.
func (s *Store) TouchAgent(ctx context.Context, id int64, at time.Time, ip, version string) error {
	_, err := s.meta.ExecContext(ctx, `UPDATE agents SET last_seen = ?, last_ip = ?, version = CASE WHEN ? = '' THEN version ELSE ? END WHERE id = ?`,
		at.Unix(), ip, version, version, id)
	return err
}

func (s *Store) RevokeAgent(ctx context.Context, id int64) error {
	res, err := s.meta.ExecContext(ctx, `UPDATE agents SET revoked = 1 WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return storage.ErrNotFound
	}
	return nil
}

// DeleteAgent forgets a host entirely (it can enroll again with a join token).
func (s *Store) DeleteAgent(ctx context.Context, id int64) error {
	res, err := s.meta.ExecContext(ctx, `DELETE FROM agents WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return storage.ErrNotFound
	}
	return nil
}

const joinCols = `id, name, prefix, hash, created, expires, uses_left, uses`

func scanJoin(sc interface{ Scan(...any) error }) (storage.JoinToken, error) {
	var t storage.JoinToken
	var c, e int64
	err := sc.Scan(&t.ID, &t.Name, &t.Prefix, &t.Hash, &c, &e, &t.UsesLeft, &t.Uses)
	t.CreatedAt, t.ExpiresAt = fromUnix(c), fromUnix(e)
	return t, err
}

func (s *Store) CreateJoinToken(ctx context.Context, t *storage.JoinToken) error {
	return s.meta.QueryRowContext(ctx, `INSERT INTO join_tokens(name, prefix, hash, created, expires, uses_left) VALUES(?,?,?,?,?,?) RETURNING id`,
		t.Name, t.Prefix, t.Hash, t.CreatedAt.Unix(), unixOrZero(t.ExpiresAt), t.UsesLeft).Scan(&t.ID)
}

// UseJoinToken consumes one use of a valid token atomically. It returns ErrNotFound when the
// token is unknown, expired or used up.
func (s *Store) UseJoinToken(ctx context.Context, hash []byte, now time.Time) (*storage.JoinToken, error) {
	t, err := scanJoin(s.meta.QueryRowContext(ctx, `UPDATE join_tokens SET uses = uses + 1, uses_left = CASE WHEN uses_left > 0 THEN uses_left - 1 ELSE uses_left END
		WHERE hash = ? AND uses_left != 0 AND (expires = 0 OR expires > ?)
		RETURNING `+joinCols, hash, now.Unix()))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, storage.ErrNotFound
	}
	return &t, err
}

func (s *Store) JoinTokens(ctx context.Context) ([]storage.JoinToken, error) {
	rows, err := s.meta.QueryContext(ctx, `SELECT `+joinCols+` FROM join_tokens ORDER BY created DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []storage.JoinToken{}
	for rows.Next() {
		t, err := scanJoin(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) DeleteJoinToken(ctx context.Context, id int64) error {
	res, err := s.meta.ExecContext(ctx, `DELETE FROM join_tokens WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return storage.ErrNotFound
	}
	return nil
}
