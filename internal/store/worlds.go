package store

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var worldName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,47}$`)

func ValidWorldName(name string) bool { return worldName.MatchString(name) }

type World struct {
	Name string `json:"name"`
	Seed string `json:"seed"`
}

// DeleteWorld removes metadata and records the action in one transaction.
func (s *Store) DeleteWorld(ctx context.Context, actor int64, id, name string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `DELETE FROM worlds WHERE profile_id=? AND name=?`, id, name)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrNotFound
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_log(user_id,action,target,created_at) VALUES(?,?,?,?)`, actor, "world.delete", id+"/"+name, now()); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Worlds(ctx context.Context, id string) ([]World, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT name,seed FROM worlds WHERE profile_id=? ORDER BY created_at,name`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	worlds := []World{}
	for rows.Next() {
		var w World
		if err = rows.Scan(&w.Name, &w.Seed); err != nil {
			return nil, err
		}
		worlds = append(worlds, w)
	}
	return worlds, rows.Err()
}
func (s *Store) CreateWorld(ctx context.Context, actor int64, id string, w World) error {
	if !worldName.MatchString(w.Name) || len(w.Seed) > 128 || strings.ContainsAny(w.Seed, "\r\n\x00") {
		return errors.New("некорректное имя мира или seed")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `INSERT INTO worlds(profile_id,name,seed,created_at) SELECT id,?,?,? FROM profiles WHERE id=? ON CONFLICT DO NOTHING`, w.Name, w.Seed, now(), id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("профиль не найден или мир уже существует: %w", ErrConflict)
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_log(user_id,action,target,created_at) VALUES(?,?,?,?)`, actor, "world.create", id+"/"+w.Name, now()); err != nil {
		return err
	}
	return tx.Commit()
}
