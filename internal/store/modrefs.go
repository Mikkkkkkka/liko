package store

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"liko/internal/profile"
)

var modHash = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ReferencedMods scans every revision, including older and currently running ones.
func (s *Store) ReferencedMods(ctx context.Context) (map[string]struct{}, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT config_json FROM profile_revisions`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	refs := make(map[string]struct{})
	for rows.Next() {
		var raw string
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if !strings.HasPrefix(strings.TrimSpace(raw), "{") {
			return nil, fmt.Errorf("некорректная редакция профиля")
		}
		var config profile.Configuration
		if err = json.Unmarshal([]byte(raw), &config); err != nil {
			return nil, fmt.Errorf("не удалось прочитать редакцию профиля: %w", err)
		}
		for _, mod := range config.Mods {
			if !modHash.MatchString(mod.SHA256) {
				return nil, fmt.Errorf("некорректная ссылка на мод в редакции")
			}
			refs[mod.SHA256] = struct{}{}
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return refs, nil
}
