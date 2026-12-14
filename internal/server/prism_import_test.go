package server

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"liko/internal/docker"
	"liko/internal/modfiles"
	"liko/internal/prism"
	"liko/internal/store"
	_ "modernc.org/sqlite"
)

type importRunner struct {
	running bool
	copied  bool
}

func (d *importRunner) Run(_ context.Context, args ...string) (string, error) {
	switch args[0] {
	case "container":
		if d.running && !strings.Contains(strings.Join(args, " "), "previous") {
			return "abc", nil
		}
	case "inspect":
		return `[{"Config":{"Labels":{"org.liko.managed":"true"}},"State":{"Running":true}}]`, nil
	case "create":
		return "0123456789abcdef", nil
	case "cp":
		root := strings.TrimSuffix(args[1], string(os.PathSeparator)+".")
		b, err := os.ReadFile(filepath.Join(root, "world-1", "level.dat"))
		d.copied = err == nil && string(b) == "world-data"
	}
	return "", nil
}
func TestPrismImportAPI(t *testing.T) {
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
	admin, err := s.CreateUser(ctx, nil, "admin", "unused", "admin")
	if err != nil {
		t.Fatal(err)
	}
	token, err := s.CreateSession(ctx, admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	editor, err := s.CreateUser(ctx, &admin.ID, "editor", "unused", "editor")
	if err != nil {
		t.Fatal(err)
	}
	editorToken, err := s.CreateSession(ctx, editor.ID)
	if err != nil {
		t.Fatal(err)
	}
	runner := &importRunner{}
	h := New(t.TempDir(), &API{Store: s, Docker: docker.New(runner), Mods: &modfiles.Files{Dir: t.TempDir()}})
	var archive bytes.Buffer
	z := zip.NewWriter(&archive)
	for name, content := range map[string]string{"mmc-pack.json": `{"components":[{"uid":"net.minecraft","version":"1.21.1"},{"uid":"net.neoforged","version":"21.1.1"}]}`, "minecraft/saves/My World/level.dat": "world-data"} {
		f, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.Write([]byte(content)); e != nil {
			t.Fatal(e)
		}
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	request := func(path, token string, options any) *httptest.ResponseRecorder {
		var body bytes.Buffer
		mp := multipart.NewWriter(&body)
		if options != nil {
			b, e := json.Marshal(options)
			if e != nil {
				t.Fatal(e)
			}
			if e = mp.WriteField("options", string(b)); e != nil {
				t.Fatal(e)
			}
		}
		f, e := mp.CreateFormFile("archive", "prism.zip")
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.Write(archive.Bytes()); e != nil {
			t.Fatal(e)
		}
		if e = mp.Close(); e != nil {
			t.Fatal(e)
		}
		req := httptest.NewRequest("POST", path, &body)
		req.Header.Set("Content-Type", mp.FormDataContentType())
		if token != "" {
			req.AddCookie(&http.Cookie{Name: "liko_session", Value: token})
		}
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		return res
	}
	if res := request("/api/prism/preview", "", nil); res.Code != 401 {
		t.Fatal(res.Code)
	}
	if res := request("/api/prism/preview", editorToken, nil); res.Code != 403 {
		t.Fatal(res.Code)
	}
	res := request("/api/prism/preview", token, nil)
	if res.Code != 200 {
		t.Fatal(res.Code, res.Body.String())
	}
	var preview prism.ImportPreview
	if err = json.Unmarshal(res.Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	opts := prismOptions{ID: "imported", Name: "Imported", Checksum: preview.Checksum, Sides: map[string]string{}}
	if res = request("/api/prism/import", token, opts); res.Code != 400 {
		t.Fatal("missing EULA", res.Code, res.Body.String())
	}
	opts.EULA = true
	bad := opts
	bad.Checksum = "wrong"
	if res = request("/api/prism/import", token, bad); res.Code != 400 {
		t.Fatal("checksum", res.Code, res.Body.String())
	}
	runner.running = true
	if res = request("/api/prism/import", token, opts); res.Code != 409 {
		t.Fatal("running", res.Code, res.Body.String())
	}
	if _, err = s.SnapshotProfile(ctx, "imported"); err != store.ErrNotFound {
		t.Fatal("profile created while running", err)
	}
	runner.running = false
	if res = request("/api/prism/import", token, opts); res.Code != 201 {
		t.Fatal(res.Code, res.Body.String())
	}
	if !runner.copied {
		t.Fatal("world not copied into volume")
	}
	snap, err := s.SnapshotProfile(ctx, "imported")
	if err != nil || len(snap.Worlds) != 1 || snap.Worlds[0].Name != "world-1" {
		t.Fatal(snap, err)
	}
	if res = request("/api/prism/import", token, opts); res.Code != 409 {
		t.Fatal("duplicate", res.Code, res.Body.String())
	}
}
