// Package store implements persistent application data using database/sql.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"liko/internal/profile"
)

var ErrConflict = errors.New("revision conflict")
var ErrNotFound = errors.New("not found")

type Store struct{ DB *sql.DB }

// Migrate applies schema changes atomically and refuses an unknown future schema.
func (s *Store) Migrate(ctx context.Context) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version > 2 {
		return fmt.Errorf("unsupported database version %d", version)
	}
	if version == 0 {
		_, err = tx.ExecContext(ctx, `
CREATE TABLE users (id INTEGER PRIMARY KEY, username TEXT NOT NULL UNIQUE COLLATE NOCASE, password_hash TEXT NOT NULL, role TEXT NOT NULL CHECK(role IN ('player','editor','admin')), created_at TEXT NOT NULL);
CREATE TABLE sessions (token_hash TEXT PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, expires_at TEXT NOT NULL);
CREATE TABLE profiles (id TEXT PRIMARY KEY, current_revision INTEGER NOT NULL, created_at TEXT NOT NULL);
CREATE TABLE profile_revisions (profile_id TEXT NOT NULL REFERENCES profiles(id) ON DELETE CASCADE, revision INTEGER NOT NULL, config_json TEXT NOT NULL, eula_accepted INTEGER NOT NULL CHECK(eula_accepted=1), created_by INTEGER NOT NULL REFERENCES users(id), created_at TEXT NOT NULL, PRIMARY KEY(profile_id, revision));
CREATE TABLE audit_log (id INTEGER PRIMARY KEY, user_id INTEGER REFERENCES users(id), action TEXT NOT NULL, target TEXT NOT NULL, created_at TEXT NOT NULL);
PRAGMA user_version = 1;`)
		if err != nil {
			return err
		}
	}
	if version < 2 {
		_, err = tx.ExecContext(ctx, `CREATE TABLE worlds (profile_id TEXT NOT NULL REFERENCES profiles(id) ON DELETE CASCADE, name TEXT NOT NULL, seed TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, PRIMARY KEY(profile_id,name));
INSERT INTO worlds(profile_id,name,seed,created_at) SELECT id,'world','',created_at FROM profiles;
PRAGMA user_version=2;`)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

type Profile struct {
	ID            string                `json:"id"`
	Revision      int                   `json:"revision"`
	Configuration profile.Configuration `json:"configuration"`
}

func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }

func (s *Store) AuditAction(ctx context.Context, actor int64, action, target string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO audit_log(user_id,action,target,created_at) VALUES(?,?,?,?)`, actor, action, target, now())
	return err
}

// DeleteProfile removes a specific revision and records the action atomically.
func (s *Store) DeleteProfile(ctx context.Context, actor int64, id string, expected int) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `DELETE FROM profiles WHERE id=? AND current_revision=?`, id, expected)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrConflict
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_log(user_id,action,target,created_at) VALUES(?,?,?,?)`, actor, "profile.delete", id, now()); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Profiles(ctx context.Context) ([]Profile, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.current_revision, r.config_json FROM profiles p JOIN profile_revisions r ON r.profile_id=p.id AND r.revision=p.current_revision ORDER BY p.created_at, p.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Profile{}
	for rows.Next() {
		var p Profile
		var raw string
		if err = rows.Scan(&p.ID, &p.Revision, &raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(raw), &p.Configuration); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

func (s *Store) Revision(ctx context.Context, id string, revision int) (Profile, error) {
	var p Profile
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT profile_id, revision, config_json FROM profile_revisions WHERE profile_id=? AND revision=?`, id, revision).Scan(&p.ID, &p.Revision, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, err
	}
	err = json.Unmarshal([]byte(raw), &p.Configuration)
	return p, err
}

// SaveProfile appends an immutable revision using optimistic concurrency control.
func (s *Store) SaveProfile(ctx context.Context, actor int64, id string, expected int, config profile.Configuration, eula bool) (Profile, error) {
	if _, err := profile.New(id, config); err != nil {
		return Profile{}, err
	}
	if !eula {
		return Profile{}, fmt.Errorf("%w: EULA must be accepted", profile.ErrInvalid)
	}
	raw, err := json.Marshal(config)
	if err != nil {
		return Profile{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Profile{}, err
	}
	defer tx.Rollback()
	if expected == 0 {
		result, err := tx.ExecContext(ctx, `INSERT INTO profiles(id,current_revision,created_at) VALUES(?,1,?) ON CONFLICT(id) DO NOTHING`, id, now())
		if err != nil {
			return Profile{}, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return Profile{}, err
		}
		if count != 1 {
			return Profile{}, ErrConflict
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO worlds(profile_id,name,seed,created_at) VALUES(?,'world','',?)`, id, now()); err != nil {
			return Profile{}, err
		}
	} else {
		result, err := tx.ExecContext(ctx, `UPDATE profiles SET current_revision=current_revision+1 WHERE id=? AND current_revision=?`, id, expected)
		if err != nil {
			return Profile{}, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return Profile{}, err
		}
		if count != 1 {
			return Profile{}, ErrConflict
		}
	}
	n := expected + 1
	stamp := now()
	if _, err = tx.ExecContext(ctx, `INSERT INTO profile_revisions(profile_id,revision,config_json,eula_accepted,created_by,created_at) VALUES(?,?,?,1,?,?)`, id, n, string(raw), actor, stamp); err != nil {
		return Profile{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_log(user_id,action,target,created_at) VALUES(?,?,?,?)`, actor, "profile.save", id, stamp); err != nil {
		return Profile{}, err
	}
	if err = tx.Commit(); err != nil {
		return Profile{}, err
	}
	return Profile{ID: id, Revision: n, Configuration: config}, nil
}
