package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"liko/internal/store"
	_ "modernc.org/sqlite"
)

func TestAccountsRolesAndRevisions(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(`PRAGMA foreign_keys=ON`); err != nil {
		t.Fatal(err)
	}
	s := &store.Store{DB: db}
	if err = s.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err = s.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	h := New(t.TempDir(), &API{Store: s})
	request := func(method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	check := func(w *httptest.ResponseRecorder, status int) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("got %d, want %d: %s", w.Code, status, w.Body.String())
		}
	}
	check(request("GET", "/api/profiles", "", nil), 401)
	check(request("POST", "/api/setup", `{"username":"admin","password":"password-12345"}`, nil), 201)
	check(request("POST", "/api/setup", `{"username":"admin2","password":"password-12345"}`, nil), 409)
	w := request("POST", "/api/login", `{"username":"admin","password":"password-12345"}`, nil)
	check(w, 200)
	admin := w.Result().Cookies()[0]
	check(request("POST", "/api/users", `{"username":"player","password":"password-12345","role":"player"}`, admin), 201)
	check(request("POST", "/api/users", `{"username":"editor","password":"password-12345","role":"editor"}`, admin), 201)
	w = request("POST", "/api/login", `{"username":"player","password":"password-12345"}`, nil)
	check(w, 200)
	player := w.Result().Cookies()[0]
	check(request("GET", "/api/users", "", player), 403)
	body := `{"id":"friends","expectedRevision":0,"eulaAccepted":true,"configuration":{"name":"Friends","minecraftVersion":"1.21.1","loader":"neoforge","loaderVersion":"21.1.1","image":"itzg/minecraft-server:java21","memoryMb":4096,"mods":[]}}`
	check(request("POST", "/api/profiles", body, player), 403)
	w = request("POST", "/api/login", `{"username":"editor","password":"password-12345"}`, nil)
	check(w, 200)
	editor := w.Result().Cookies()[0]
	check(request("GET", "/api/users", "", editor), 403)
	check(request("POST", "/api/profiles", body, editor), 200)
	check(request("POST", "/api/profiles/friends/worlds", `{"name":"new_world","seed":"123"}`, player), 403)
	check(request("POST", "/api/profiles/friends/worlds", `{"name":"../unsafe","seed":"123"}`, editor), 400)
	check(request("POST", "/api/profiles/friends/worlds", `{"name":"new_world","seed":"123"}`, editor), 201)
	check(request("POST", "/api/profiles/friends/worlds", `{"name":"new_world","seed":"123"}`, editor), 400)
	w = request("GET", "/api/profiles/friends/worlds", "", player)
	check(w, 200)
	if !strings.Contains(w.Body.String(), `"name":"world"`) || !strings.Contains(w.Body.String(), `"name":"new_world"`) {
		t.Fatalf("world list: %s", w.Body.String())
	}
	updated := strings.Replace(strings.Replace(body, `"expectedRevision":0`, `"expectedRevision":1`, 1), `"name":"Friends"`, `"name":"New name"`, 1)
	check(request("PUT", "/api/profiles/friends", updated, editor), 200)
	check(request("PUT", "/api/profiles/friends", updated, admin), 409)
	w = request("GET", "/api/profiles/friends/revisions/1", "", player)
	check(w, 200)
	var old store.Profile
	if err = json.Unmarshal(w.Body.Bytes(), &old); err != nil || old.Configuration.Name != "Friends" {
		t.Fatalf("old revision: %s, %v", w.Body.String(), err)
	}
	check(request("PUT", "/api/users/1/role", `{"role":"player"}`, admin), 409)
	check(request("POST", "/api/logout", "", player), 200)
	check(request("GET", "/api/profiles", "", player), 401)
	profiles, err := s.Profiles(context.Background())
	if err != nil || len(profiles) != 1 || profiles[0].Revision != 2 || profiles[0].Configuration.Name != "New name" {
		t.Fatalf("saved profiles: %+v, %v", profiles, err)
	}
}
