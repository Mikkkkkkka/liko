package server

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"liko/internal/docker"
	"liko/internal/modfiles"
	"liko/internal/profile"
	"liko/internal/store"
	_ "modernc.org/sqlite"
)

type statusRunner struct{ running bool }

func (f *statusRunner) Run(_ context.Context, args ...string) (string, error) {
	if args[0] == "container" {
		return "id", nil
	}
	if args[0] == "inspect" {
		state := "exited"
		if f.running {
			state = "running"
		}
		return `[{"Config":{"Labels":{"org.liko.managed":"true","org.liko.profile":"friends","org.liko.revision":"1"}},"State":{"Status":"` + state + `"}}]`, nil
	}
	return "", nil
}
func TestDownloadUsesRunningRevisionAndRequiresLogin(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	s := &store.Store{DB: db}
	ctx := context.Background()
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	u, err := s.CreateUser(ctx, nil, "admin", "unused", "admin")
	if err != nil {
		t.Fatal(err)
	}
	token, err := s.CreateSession(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	player, err := s.CreateUser(ctx, &u.ID, "player", "unused", "player")
	if err != nil {
		t.Fatal(err)
	}
	playerToken, err := s.CreateSession(ctx, player.ID)
	if err != nil {
		t.Fatal(err)
	}
	c := profile.Configuration{Name: "Friends", MinecraftVersion: "1.21.1", Loader: "neoforge", LoaderVersion: "21.1.1", Image: "itzg/minecraft-server:java21", MemoryMB: 4096}
	if _, err = s.SaveProfile(ctx, u.ID, "friends", 0, c, true); err != nil {
		t.Fatal(err)
	}
	c.LoaderVersion = "21.1.2"
	if _, err = s.SaveProfile(ctx, u.ID, "friends", 1, c, true); err != nil {
		t.Fatal(err)
	}
	runner := &statusRunner{running: true}
	h := New(t.TempDir(), &API{Store: s, Docker: docker.New(runner), Mods: &modfiles.Files{Dir: t.TempDir()}})
	request := func(auth bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/server/prism.zip", nil)
		if auth {
			r.AddCookie(&http.Cookie{Name: "liko_session", Value: token})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if got := request(false); got.Code != 401 {
		t.Fatal(got.Code)
	}
	playerRequest := httptest.NewRequest("GET", "/api/server/prism.zip", nil)
	playerRequest.AddCookie(&http.Cookie{Name: "liko_session", Value: playerToken})
	playerResponse := httptest.NewRecorder()
	h.ServeHTTP(playerResponse, playerRequest)
	if playerResponse.Code != 200 {
		t.Fatalf("player download: %d %s", playerResponse.Code, playerResponse.Body.String())
	}
	w := request(true)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Header().Get("Content-Disposition"), "friends-r1.zip") {
		t.Fatal(w.Header())
	}
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range z.File {
		if f.Name == "mmc-pack.json" {
			found = true
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			var data struct {
				Components []struct {
					Version string `json:"version"`
				} `json:"components"`
			}
			err = json.NewDecoder(r).Decode(&data)
			r.Close()
			if err != nil || len(data.Components) != 2 || data.Components[1].Version != "21.1.1" {
				t.Fatalf("manifest %+v %v", data, err)
			}
		}
	}
	if !found {
		t.Fatal("manifest is missing")
	}
	runner.running = false
	if w = request(true); w.Code != 409 {
		t.Fatalf("stopped: %d", w.Code)
	}
}
