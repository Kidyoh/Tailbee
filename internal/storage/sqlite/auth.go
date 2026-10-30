package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/kidyoh/tailbee/internal/storage"
)

const authSchema = `
CREATE TABLE IF NOT EXISTS users (
	id         INTEGER PRIMARY KEY,
	username   TEXT NOT NULL UNIQUE COLLATE NOCASE,
	role       TEXT NOT NULL,
	password   TEXT NOT NULL,
	disabled   INTEGER NOT NULL DEFAULT 0,
	created    INTEGER NOT NULL,
	last_login INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS sessions (
	id        INTEGER PRIMARY KEY,
	user_id   INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	hash      BLOB NOT NULL UNIQUE,
	created   INTEGER NOT NULL,
	expires   INTEGER NOT NULL,
	last_seen INTEGER NOT NULL,
	ip        TEXT NOT NULL DEFAULT '',
	ua        TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS sessions_user ON sessions(user_id);
CREATE TABLE IF NOT EXISTS api_tokens (
	id        INTEGER PRIMARY KEY,
	user_id   INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name      TEXT NOT NULL,
	prefix    TEXT NOT NULL,
	hash      BLOB NOT NULL UNIQUE,
	created   INTEGER NOT NULL,
	expires   INTEGER NOT NULL DEFAULT 0,
	last_used INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS api_tokens_user ON api_tokens(user_id);
`

// ErrConflict is returned when a unique value (username) is taken.
var ErrConflict = errors.New("already exists")

func unixOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func fromUnix(v int64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	return time.Unix(v, 0).UTC()
}

// ---- users ----

const userCols = `id, username, role, password, disabled, created, last_login`

func scanUser(sc interface{ Scan(...any) error }) (storage.User, error) {
	var u storage.User
	var created, last int64
	err := sc.Scan(&u.ID, &u.Username, &u.Role, &u.PasswordHash, &u.Disabled, &created, &last)
	u.CreatedAt, u.LastLogin = fromUnix(created), fromUnix(last)
	return u, err
}

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.meta.QueryRowContext(ctx, `SELECT count(*) FROM users`).Scan(&n)
	return n, err
}

func (s *Store) CreateUser(ctx context.Context, u *storage.User) error {
	if u.CreatedAt.IsZero() {
		u.CreatedAt = time.Now().UTC()
	}
	err := s.meta.QueryRowContext(ctx, `INSERT INTO users(username, role, password, disabled, created) VALUES(?,?,?,?,?) RETURNING id`,
		u.Username, u.Role, u.PasswordHash, u.Disabled, u.CreatedAt.Unix()).Scan(&u.ID)
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return ErrConflict
	}
	return err
}

func (s *Store) UpdateUser(ctx context.Context, u *storage.User) error {
	res, err := s.meta.ExecContext(ctx, `UPDATE users SET username = ?, role = ?, password = ?, disabled = ?, last_login = ? WHERE id = ?`,
		u.Username, u.Role, u.PasswordHash, u.Disabled, unixOrZero(u.LastLogin), u.ID)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return ErrConflict
		}
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return storage.ErrNotFound
	}
	return nil
}

func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	tx, err := s.meta.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// foreign keys are not enabled on this connection; clean up explicitly
	for _, q := range []string{`DELETE FROM sessions WHERE user_id = ?`, `DELETE FROM api_tokens WHERE user_id = ?`} {
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return storage.ErrNotFound
	}
	return tx.Commit()
}

func (s *Store) UserByID(ctx context.Context, id int64) (*storage.User, error) {
	u, err := scanUser(s.meta.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, storage.ErrNotFound
	}
	return &u, err
}

func (s *Store) UserByName(ctx context.Context, name string) (*storage.User, error) {
	u, err := scanUser(s.meta.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE username = ?`, name))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, storage.ErrNotFound
	}
	return &u, err
}

func (s *Store) Users(ctx context.Context) ([]storage.User, error) {
	rows, err := s.meta.QueryContext(ctx, `SELECT `+userCols+` FROM users ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []storage.User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// ---- sessions ----

func (s *Store) CreateSession(ctx context.Context, x *storage.Session) error {
	return s.meta.QueryRowContext(ctx, `INSERT INTO sessions(user_id, hash, created, expires, last_seen, ip, ua) VALUES(?,?,?,?,?,?,?) RETURNING id`,
		x.UserID, x.Hash, x.CreatedAt.Unix(), x.ExpiresAt.Unix(), x.LastSeen.Unix(), x.IP, x.UserAgent).Scan(&x.ID)
}

const sessionCols = `id, user_id, hash, created, expires, last_seen, ip, ua`

func scanSession(sc interface{ Scan(...any) error }) (storage.Session, error) {
	var x storage.Session
	var c, e, l int64
	err := sc.Scan(&x.ID, &x.UserID, &x.Hash, &c, &e, &l, &x.IP, &x.UserAgent)
	x.CreatedAt, x.ExpiresAt, x.LastSeen = fromUnix(c), fromUnix(e), fromUnix(l)
	return x, err
}

func (s *Store) SessionByHash(ctx context.Context, hash []byte) (*storage.Session, error) {
	x, err := scanSession(s.meta.QueryRowContext(ctx, `SELECT `+sessionCols+` FROM sessions WHERE hash = ?`, hash))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, storage.ErrNotFound
	}
	return &x, err
}

func (s *Store) Sessions(ctx context.Context, userID int64) ([]storage.Session, error) {
	rows, err := s.meta.QueryContext(ctx, `SELECT `+sessionCols+` FROM sessions WHERE user_id = ? ORDER BY last_seen DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []storage.Session{}
	for rows.Next() {
		x, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// TouchSession extends a session (sliding expiry).
func (s *Store) TouchSession(ctx context.Context, id int64, lastSeen, expires time.Time) error {
	_, err := s.meta.ExecContext(ctx, `UPDATE sessions SET last_seen = ?, expires = ? WHERE id = ?`, lastSeen.Unix(), expires.Unix(), id)
	return err
}

// DeleteSessions removes one session of a user (id > 0), or all of them except keep.
func (s *Store) DeleteSessions(ctx context.Context, userID, id, keep int64) (int64, error) {
	var res sql.Result
	var err error
	if id > 0 {
		res, err = s.meta.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND id = ?`, userID, id)
	} else {
		res, err = s.meta.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND id != ?`, userID, keep)
	}
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// TrimSessions keeps a user's most recently used sessions and deletes the rest.
func (s *Store) TrimSessions(ctx context.Context, userID int64, keep int) error {
	_, err := s.meta.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND id NOT IN (
		SELECT id FROM sessions WHERE user_id = ? ORDER BY last_seen DESC, id DESC LIMIT ?)`, userID, userID, keep)
	return err
}

// PruneSessions deletes expired sessions and tokens.
func (s *Store) PruneSessions(ctx context.Context, now time.Time) error {
	if _, err := s.meta.ExecContext(ctx, `DELETE FROM sessions WHERE expires < ?`, now.Unix()); err != nil {
		return err
	}
	_, err := s.meta.ExecContext(ctx, `DELETE FROM api_tokens WHERE expires != 0 AND expires < ?`, now.Unix())
	return err
}

// ---- API tokens ----

const tokenCols = `id, user_id, name, prefix, hash, created, expires, last_used`

func scanToken(sc interface{ Scan(...any) error }) (storage.APIToken, error) {
	var t storage.APIToken
	var c, e, l int64
	err := sc.Scan(&t.ID, &t.UserID, &t.Name, &t.Prefix, &t.Hash, &c, &e, &l)
	t.CreatedAt, t.ExpiresAt, t.LastUsed = fromUnix(c), fromUnix(e), fromUnix(l)
	return t, err
}

func (s *Store) CreateToken(ctx context.Context, t *storage.APIToken) error {
	return s.meta.QueryRowContext(ctx, `INSERT INTO api_tokens(user_id, name, prefix, hash, created, expires) VALUES(?,?,?,?,?,?) RETURNING id`,
		t.UserID, t.Name, t.Prefix, t.Hash, t.CreatedAt.Unix(), unixOrZero(t.ExpiresAt)).Scan(&t.ID)
}

func (s *Store) TokenByHash(ctx context.Context, hash []byte) (*storage.APIToken, error) {
	t, err := scanToken(s.meta.QueryRowContext(ctx, `SELECT `+tokenCols+` FROM api_tokens WHERE hash = ?`, hash))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, storage.ErrNotFound
	}
	return &t, err
}

func (s *Store) Tokens(ctx context.Context, userID int64) ([]storage.APIToken, error) {
	rows, err := s.meta.QueryContext(ctx, `SELECT `+tokenCols+` FROM api_tokens WHERE user_id = ? ORDER BY created DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []storage.APIToken{}
	for rows.Next() {
		t, err := scanToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) TouchToken(ctx context.Context, id int64, at time.Time) error {
	_, err := s.meta.ExecContext(ctx, `UPDATE api_tokens SET last_used = ? WHERE id = ?`, at.Unix(), id)
	return err
}

func (s *Store) DeleteToken(ctx context.Context, userID, id int64) error {
	res, err := s.meta.ExecContext(ctx, `DELETE FROM api_tokens WHERE user_id = ? AND id = ?`, userID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return storage.ErrNotFound
	}
	return nil
}
