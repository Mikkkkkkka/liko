package server

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"liko/internal/docker"
	"liko/internal/profile"
	"liko/internal/store"
	_ "modernc.org/sqlite"
)

type emptyDocker struct{}

func (emptyDocker) Run(context.Context, ...string) (string, error) { return "", nil }

func TestDeleteProfileRequiresAdminAndCurrentRevision(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(`PRAGMA foreign_keys=ON`); err != nil {
		t.Fatal(err)
	}
	s := &store.Store{DB: db}
	ctx := context.Background()
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	admin, err := s.CreateUser(ctx, nil, "admin", "unused", "admin")
	if err != nil {
		t.Fatal(err)
	}
	editor, err := s.CreateUser(ctx, &admin.ID, "editor", "unused", "editor")
	if err != nil {
		t.Fatal(err)
	}
	adminToken, err := s.CreateSession(ctx, admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	editorToken, err := s.CreateSession(ctx, editor.ID)
	if err != nil {
		t.Fatal(err)
	}
	c := profile.Configuration{Name: "Profile", MinecraftVersion: "1.21.1", Loader: "neoforge", LoaderVersion: "21.1.1", Image: "itzg/minecraft-server:java21", MemoryMB: 4096}
	for _, id := range []string{"target", "other"} {
		if _, err = s.SaveProfile(ctx, admin.ID, id, 0, c, true); err != nil {
			t.Fatal(err)
		}
	}
	h := New(t.TempDir(), &API{Store: s, Docker: docker.New(emptyDocker{})})
	request := func(token, body string) int {
		r := httptest.NewRequest("DELETE", "/api/profiles/target", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.AddCookie(&http.Cookie{Name: "liko_session", Value: token})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for _, tc := range []struct {
		token, body string
		status      int
	}{{"", `{"id":"target","revision":1}`, 401}, {editorToken, `{"id":"target","revision":1}`, 403}, {adminToken, `{"id":"wrong","revision":1}`, 400}, {adminToken, `{"id":"target","revision":2}`, 409}, {adminToken, `{"id":"target","revision":1}`, 200}, {adminToken, `{"id":"target","revision":1}`, 404}} {
		if code := request(tc.token, tc.body); code != tc.status {
			t.Fatalf("got %d want %d", code, tc.status)
		}
	}
	profiles, err := s.Profiles(ctx)
	if err != nil || len(profiles) != 1 || profiles[0].ID != "other" {
		t.Fatalf("profiles=%+v err=%v", profiles, err)
	}
	worlds, err := s.Worlds(ctx, "target")
	if err != nil || len(worlds) != 0 {
		t.Fatalf("worlds=%+v err=%v", worlds, err)
	}
}
