package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestReferencedModsIncludesOldRevisionsAndRejectsBadJSON(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	s := &Store{DB: db}
	ctx := context.Background()
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO profile_revisions(profile_id,revision,config_json,eula_accepted,created_by,created_at) VALUES('p',1,?,1,1,''),('p',2,?,1,1,'')`, `{"mods":[{"sha256":"`+strings.Repeat("a", 64)+`"}]}`, `{"mods":[]}`); err != nil {
		t.Fatal(err)
	}
	refs, err := s.ReferencedMods(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := refs[strings.Repeat("a", 64)]; !ok {
		t.Fatal("old revision reference lost")
	}
	if _, err = db.Exec(`UPDATE profile_revisions SET config_json='null' WHERE revision=2`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ReferencedMods(ctx); err == nil {
		t.Fatal("corrupt revision accepted")
	}
}
