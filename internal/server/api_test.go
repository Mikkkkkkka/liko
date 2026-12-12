package server

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"liko/internal/backup"
	"liko/internal/modfiles"
	"liko/internal/profile"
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
	mods := &modfiles.Files{Dir: t.TempDir()}
	h := New(t.TempDir(), &API{Store: s, Mods: mods, Backups: &backup.Service{Dir: t.TempDir()}})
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
	check(request("GET", "/api/backups", "", player), 403)
	check(request("POST", "/api/backups", `{"profileId":"friends"}`, editor), 403)
	check(request("POST", "/api/backups/upload", "", editor), 403)
	check(request("POST", "/api/backups/upload", "", player), 403)
	check(request("GET", "/api/backups", "", admin), 200)
	var backupArchive bytes.Buffer
	backupWriter := zip.NewWriter(&backupArchive)
	manifestFile, err := backupWriter.Create("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	backupConfig := profile.Configuration{Name: "Example", MinecraftVersion: "1.21.1", Loader: "neoforge", LoaderVersion: "21.1.1", Image: "itzg/minecraft-server:java21", MemoryMB: 4096}
	manifest := backup.Manifest{Version: 1, CreatedAt: time.Now(), Profile: store.ProfileSnapshot{ID: "example", CurrentRevision: 1, Revisions: []profile.Configuration{backupConfig}}}
	if err = json.NewEncoder(manifestFile).Encode(manifest); err != nil {
		t.Fatal(err)
	}
	if err = backupWriter.Close(); err != nil {
		t.Fatal(err)
	}
	backupReq := httptest.NewRequest("POST", "/api/backups/upload", bytes.NewReader(backupArchive.Bytes()))
	backupReq.Header.Set("Content-Type", "application/zip")
	backupReq.AddCookie(admin)
	backupRes := httptest.NewRecorder()
	h.ServeHTTP(backupRes, backupReq)
	check(backupRes, 201)
	var uploadedBackup backup.Entry
	if err = json.Unmarshal(backupRes.Body.Bytes(), &uploadedBackup); err != nil || uploadedBackup.ID == "" {
		t.Fatal(backupRes.Body.String())
	}
	backupURL := "/api/backups/" + uploadedBackup.ID
	deleteBody := `{"id":"` + uploadedBackup.ID + `"}`
	check(request("DELETE", backupURL, deleteBody, nil), 401)
	check(request("DELETE", backupURL, deleteBody, player), 403)
	check(request("DELETE", backupURL, deleteBody, editor), 403)
	check(request("DELETE", backupURL, `{"id":"different"}`, admin), 400)
	check(request("GET", backupURL, "", admin), 200)
	w = request("GET", "/api/backups", "", admin)
	check(w, 200)
	if !strings.Contains(w.Body.String(), `"profileId":"example"`) {
		t.Fatalf("uploaded backup missing: %s", w.Body.String())
	}
	check(request("DELETE", backupURL, deleteBody, admin), 200)
	check(request("GET", backupURL, "", admin), 404)
	check(request("DELETE", backupURL, deleteBody, admin), 404)
	w = request("GET", "/api/backups", "", admin)
	check(w, 200)
	if strings.Contains(w.Body.String(), uploadedBackup.ID) {
		t.Fatalf("deleted backup remains listed: %s", w.Body.String())
	}
	var archive bytes.Buffer
	zw := zip.NewWriter(&archive)
	zf, err := zw.Create("META-INF/mods.toml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = zf.Write([]byte("mod")); err != nil {
		t.Fatal(err)
	}
	if err = zw.Close(); err != nil {
		t.Fatal(err)
	}
	upload := func(cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/mod-files?name=example.jar&side=both", bytes.NewReader(archive.Bytes()))
		req.Header.Set("Content-Type", "application/java-archive")
		req.AddCookie(cookie)
		out := httptest.NewRecorder()
		h.ServeHTTP(out, req)
		return out
	}
	check(upload(player), 403)
	w = upload(editor)
	check(w, 201)
	var uploaded struct {
		SHA256 string `json:"sha256"`
	}
	if err = json.Unmarshal(w.Body.Bytes(), &uploaded); err != nil || len(uploaded.SHA256) != 64 {
		t.Fatal(w.Body.String())
	}
	path, err := mods.Path(uploaded.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-48 * time.Hour)
	if err = os.Chtimes(path, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	check(request("GET", "/api/mod-files/cleanup", "", editor), 403)
	w = request("GET", "/api/mod-files/cleanup", "", admin)
	check(w, 200)
	if !strings.Contains(w.Body.String(), uploaded.SHA256) {
		t.Fatalf("preview: %s", w.Body.String())
	}
	modProfile := strings.Replace(body, `"id":"friends"`, `"id":"modded"`, 1)
	modProfile = strings.Replace(modProfile, `"mods":[]`, `"mods":[{"fileName":"example.jar","sha256":"`+uploaded.SHA256+`","side":"both"}]`, 1)
	missingProfile := strings.Replace(modProfile, uploaded.SHA256, strings.Repeat("0", 64), 1)
	check(request("POST", "/api/profiles", missingProfile, editor), 400)
	check(request("POST", "/api/profiles", modProfile, editor), 200)
	w = request("POST", "/api/mod-files/cleanup", `{"hashes":["`+uploaded.SHA256+`"]}`, admin)
	check(w, 200)
	if !strings.Contains(w.Body.String(), `"count":0`) {
		t.Fatalf("referenced mod was cleaned: %s", w.Body.String())
	}
	if _, err = os.Stat(path); err != nil {
		t.Fatal(err)
	}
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
	if err != nil || len(profiles) != 2 {
		t.Fatalf("saved profiles: %+v, %v", profiles, err)
	}
	var found bool
	for _, p := range profiles {
		if p.ID == "friends" && p.Revision == 2 && p.Configuration.Name == "New name" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing updated profile: %+v", profiles)
	}
}
