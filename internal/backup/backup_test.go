package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"liko/internal/docker"
	"liko/internal/modfiles"
	"liko/internal/profile"
	"liko/internal/store"
	_ "modernc.org/sqlite"
)

type runner struct {
	sourceExists bool
	restored     []byte
}

func (f *runner) Run(_ context.Context, args ...string) (string, error) {
	switch args[0] {
	case "container", "ps":
		return "", nil
	case "volume":
		if args[1] == "ls" && f.sourceExists {
			return strings.TrimSuffix(strings.TrimPrefix(args[4], "name=^"), "$"), nil
		}
		return "", nil
	case "create":
		return strings.Repeat("a", 64), nil
	case "cp":
		if strings.HasPrefix(args[1], strings.Repeat("a", 64)+":") {
			target := filepath.Join(args[2], "world")
			if err := os.MkdirAll(target, 0700); err != nil {
				return "", err
			}
			return "", os.WriteFile(filepath.Join(target, "level.dat"), []byte("world-data"), 0600)
		}
		data, err := os.ReadFile(filepath.Join(strings.TrimSuffix(args[1], string(os.PathSeparator)+"."), "world", "level.dat"))
		f.restored = data
		return "", err
	default:
		return "", nil
	}
}
func jar(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	f, err := z.Create("mod.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write([]byte("mod")); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func TestBackupAndRestoreToNewProfile(t *testing.T) {
	ctx := context.Background()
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
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	user, err := s.CreateUser(ctx, nil, "admin", "unused", "admin")
	if err != nil {
		t.Fatal(err)
	}
	mods := &modfiles.Files{Dir: filepath.Join(t.TempDir(), "mods")}
	hash, err := mods.Put(bytes.NewReader(jar(t)))
	if err != nil {
		t.Fatal(err)
	}
	c := profile.Configuration{Name: "Example", MinecraftVersion: "1.21.1", Loader: "neoforge", LoaderVersion: "21.1.1", Image: "itzg/minecraft-server:java21", MemoryMB: 4096, Mods: []profile.Mod{{FileName: "test.jar", SHA256: hash, Side: "both"}}}
	if _, err = s.SaveProfile(ctx, user.ID, "example", 0, c, true); err != nil {
		t.Fatal(err)
	}
	c.Mods = nil
	if _, err = s.SaveProfile(ctx, user.ID, "example", 1, c, true); err != nil {
		t.Fatal(err)
	}
	r := &runner{sourceExists: true}
	service := &Service{Dir: filepath.Join(t.TempDir(), "backups"), Store: s, Docker: docker.New(r), Mods: mods}
	entry, err := service.Create(ctx, "example")
	if err != nil {
		t.Fatal(err)
	}
	list, err := service.List()
	if err != nil || len(list) != 1 || list[0].ID != entry.ID {
		t.Fatalf("list %+v %v", list, err)
	}
	sourcePath, err := service.Path(entry.ID)
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.Open(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	imported, err := service.Upload(ctx, source)
	source.Close()
	if err != nil {
		t.Fatal(err)
	}
	if imported.ID == entry.ID || imported.ProfileID != "example" {
		t.Fatalf("unexpected imported backup: %+v", imported)
	}
	list, err = service.List()
	if err != nil || len(list) != 2 {
		t.Fatalf("import list: %+v %v", list, err)
	}
	r.sourceExists = false
	if err = service.Restore(ctx, imported.ID, "restored", user.ID); err != nil {
		t.Fatal(err)
	}
	if string(r.restored) != "world-data" {
		t.Fatalf("bad copied data %q", r.restored)
	}
	snap, err := s.SnapshotProfile(ctx, "restored")
	if err != nil || snap.CurrentRevision != 2 || len(snap.Revisions[0].Mods) != 1 || len(snap.Revisions[1].Mods) != 0 {
		t.Fatalf("snapshot %+v err %v", snap, err)
	}
	if err = service.Restore(ctx, entry.ID, "example", user.ID); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("expected conflict: %v", err)
	}
}

func TestUploadRejectsDamagedAndUnsafeArchives(t *testing.T) {
	dir := t.TempDir()
	s := &Service{Dir: dir}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	entry, err := z.Create("../outside")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = entry.Write([]byte("bad")); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{buf.Bytes(), []byte("not a zip")} {
		if _, err = s.Upload(context.Background(), bytes.NewReader(data)); err == nil {
			t.Fatal("invalid backup accepted")
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("invalid uploads retained: %v", entries)
	}
}
func TestRestoreRejectsPathTraversal(t *testing.T) {
	dir := t.TempDir()
	id := strings.Repeat("a", 32)
	f, err := os.Create(filepath.Join(dir, id+".zip"))
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	entry, err := z.Create("../outside")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = entry.Write([]byte("bad")); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	s := &Service{Dir: dir, Mods: &modfiles.Files{Dir: filepath.Join(dir, "mods")}}
	if err = s.Restore(context.Background(), id, "new", 1); err == nil {
		t.Fatal("unsafe path accepted")
	}
}

func TestDeleteOnlySelectedBackup(t *testing.T) {
	dir := t.TempDir()
	s := &Service{Dir: dir}
	first := strings.Repeat("a", 32)
	other := strings.Repeat("b", 32)
	for _, id := range []string{first, other} {
		path, err := s.Path(id)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, []byte(id), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Delete("../outside"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("invalid ID: %v", err)
	}
	if err := s.Delete(first); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, other+".zip")); err != nil {
		t.Fatalf("other backup affected: %v", err)
	}
	if err := s.Delete(first); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("repeated delete: %v", err)
	}
	linkID := strings.Repeat("c", 32)
	if err := os.Symlink(filepath.Join(dir, other+".zip"), filepath.Join(dir, linkID+".zip")); err == nil {
		if err = s.Delete(linkID); err == nil {
			t.Fatal("symlink accepted")
		}
		if _, err = os.Stat(filepath.Join(dir, other+".zip")); err != nil {
			t.Fatal(err)
		}
	}
}
