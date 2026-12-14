package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"liko/internal/profile"
)

type ProfileSnapshot struct {
	ID              string                  `json:"id"`
	CurrentRevision int                     `json:"currentRevision"`
	Revisions       []profile.Configuration `json:"revisions"`
	Worlds          []World                 `json:"worlds"`
}

func (s *Store) SnapshotProfile(ctx context.Context, id string) (ProfileSnapshot, error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ProfileSnapshot{}, err
	}
	defer tx.Rollback()
	result := ProfileSnapshot{ID: id, Revisions: []profile.Configuration{}, Worlds: []World{}}
	err = tx.QueryRowContext(ctx, `SELECT current_revision FROM profiles WHERE id=?`, id).Scan(&result.CurrentRevision)
	if errors.Is(err, sql.ErrNoRows) {
		return result, ErrNotFound
	}
	if err != nil {
		return result, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT revision,config_json FROM profile_revisions WHERE profile_id=? ORDER BY revision`, id)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var n int
		var raw string
		var c profile.Configuration
		if err = rows.Scan(&n, &raw); err == nil {
			err = json.Unmarshal([]byte(raw), &c)
		}
		if err == nil && n != len(result.Revisions)+1 {
			err = errors.New("редакции профиля неполны")
		}
		if err == nil {
			_, err = profile.New(id, c)
		}
		if err != nil {
			rows.Close()
			return result, err
		}
		result.Revisions = append(result.Revisions, c)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return result, err
	}
	rows.Close()
	if len(result.Revisions) != result.CurrentRevision {
		return result, errors.New("редакции профиля неполны")
	}
	rows, err = tx.QueryContext(ctx, `SELECT name,seed FROM worlds WHERE profile_id=? ORDER BY name`, id)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var w World
		if err = rows.Scan(&w.Name, &w.Seed); err != nil {
			rows.Close()
			return result, err
		}
		if !ValidWorldName(w.Name) {
			rows.Close()
			return result, errors.New("неверное имя мира")
		}
		result.Worlds = append(result.Worlds, w)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return result, err
	}
	if err = tx.Commit(); err != nil {
		return result, err
	}
	return result, nil
}

func (s *Store) RestoreProfile(ctx context.Context, actor int64, id string, snap ProfileSnapshot) error {
	return s.restoreProfile(ctx, actor, id, snap, "backup.restore")
}

// ImportProfile creates a profile and its worlds as one database transaction.
func (s *Store) ImportProfile(ctx context.Context, actor int64, id string, snap ProfileSnapshot) error {
	return s.restoreProfile(ctx, actor, id, snap, "prism.import")
}

func (s *Store) restoreProfile(ctx context.Context, actor int64, id string, snap ProfileSnapshot, action string) error {
	if snap.CurrentRevision < 1 || snap.CurrentRevision != len(snap.Revisions) {
		return errors.New("неверный список редакций")
	}
	for _, c := range snap.Revisions {
		if _, err := profile.New(id, c); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, w := range snap.Worlds {
		if !ValidWorldName(w.Name) || seen[w.Name] {
			return errors.New("неверный список миров")
		}
		seen[w.Name] = true
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stamp := now()
	result, err := tx.ExecContext(ctx, `INSERT INTO profiles(id,current_revision,created_at) VALUES(?,?,?) ON CONFLICT(id) DO NOTHING`, id, snap.CurrentRevision, stamp)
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
	for i, c := range snap.Revisions {
		raw, err := json.Marshal(c)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO profile_revisions(profile_id,revision,config_json,eula_accepted,created_by,created_at) VALUES(?,?,?,1,?,?)`, id, i+1, string(raw), actor, stamp); err != nil {
			return err
		}
	}
	for _, w := range snap.Worlds {
		if _, err = tx.ExecContext(ctx, `INSERT INTO worlds(profile_id,name,seed,created_at) VALUES(?,?,?,?)`, id, w.Name, w.Seed, stamp); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_log(user_id,action,target,created_at) VALUES(?,?,?,?)`, actor, action, id, stamp); err != nil {
		return err
	}
	return tx.Commit()
}
