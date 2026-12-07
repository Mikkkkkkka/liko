package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"
)

type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

func (s *Store) UserCount(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM users`).Scan(&n)
	return n, err
}

func (s *Store) UserByName(ctx context.Context, name string) (User, string, error) {
	var u User
	var hash string
	err := s.DB.QueryRowContext(ctx, `SELECT id,username,role,password_hash FROM users WHERE username=?`, name).Scan(&u.ID, &u.Username, &u.Role, &hash)
	return u, hash, err
}

func (s *Store) CreateUser(ctx context.Context, actor *int64, username, hash, role string) (User, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	if actor == nil {
		var n int
		if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM users`).Scan(&n); err != nil {
			return User{}, err
		}
		if n != 0 {
			return User{}, ErrConflict
		}
		role = "admin"
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO users(username,password_hash,role,created_at) VALUES(?,?,?,?)`, username, hash, role, now())
	if err != nil {
		return User{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return User{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_log(user_id,action,target,created_at) VALUES(?,?,?,?)`, actor, "user.create", username, now()); err != nil {
		return User{}, err
	}
	if err = tx.Commit(); err != nil {
		return User{}, err
	}
	return User{ID: id, Username: username, Role: role}, nil
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Store) CreateSession(ctx context.Context, id int64) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b)
	_, err := s.DB.ExecContext(ctx, `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES(?,?,?)`, tokenHash(token), id, time.Now().UTC().Add(24*time.Hour).Format(time.RFC3339Nano))
	return token, err
}

func (s *Store) Session(ctx context.Context, token string) (User, error) {
	var u User
	var expires string
	err := s.DB.QueryRowContext(ctx, `SELECT u.id,u.username,u.role,s.expires_at FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=?`, tokenHash(token)).Scan(&u.ID, &u.Username, &u.Role, &expires)
	if err != nil {
		return u, err
	}
	deadline, err := time.Parse(time.RFC3339Nano, expires)
	if err != nil {
		return u, err
	}
	if !deadline.After(time.Now()) {
		return User{}, sql.ErrNoRows
	}
	return u, nil
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash=?`, tokenHash(token))
	return err
}

func (s *Store) Users(ctx context.Context) ([]User, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,username,role FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		if err = rows.Scan(&u.ID, &u.Username, &u.Role); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) UpdateRole(ctx context.Context, actor, id int64, role string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var old string
	err = tx.QueryRowContext(ctx, `SELECT role FROM users WHERE id=?`, id).Scan(&old)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if old == "admin" && role != "admin" {
		var n int
		if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM users WHERE role='admin'`).Scan(&n); err != nil {
			return err
		}
		if n <= 1 {
			return ErrConflict
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET role=? WHERE id=?`, role, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_log(user_id,action,target,created_at) VALUES(?,?,?,?)`, actor, "user.role", id, now()); err != nil {
		return err
	}
	return tx.Commit()
}

type AuditEntry struct {
	ID        int64          `json:"id"`
	Username  sql.NullString `json:"-"`
	Actor     string         `json:"actor"`
	Action    string         `json:"action"`
	Target    string         `json:"target"`
	CreatedAt string         `json:"createdAt"`
}

func (s *Store) Audit(ctx context.Context) ([]AuditEntry, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id,coalesce(u.username,'system'),a.action,a.target,a.created_at FROM audit_log a LEFT JOIN users u ON u.id=a.user_id ORDER BY a.id DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var a AuditEntry
		if err = rows.Scan(&a.ID, &a.Actor, &a.Action, &a.Target, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
