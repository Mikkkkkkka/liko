package prism

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"liko/internal/modfiles"
	"liko/internal/profile"
	"liko/internal/store"
)

func archiveFile(t *testing.T, entries map[string][]byte) string {
	t.Helper()
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	for name, contents := range entries {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write(contents); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "instance.zip")
	if err := os.WriteFile(file, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestImportAndExportModWithBrackets(t *testing.T) {
	name := "CameraOverhaul-v2.0.6-neoforge+mc[1.21.0-1.21.1].jar"
	jar := jarBytes(t)
	file := archiveFile(t, map[string][]byte{"mmc-pack.json": packJSON, "minecraft/mods/" + name: jar})
	a, err := OpenImport(file)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if len(a.Preview.Mods) != 1 || a.Preview.Mods[0] != name {
		t.Fatalf("preview: %+v", a.Preview.Mods)
	}
	files := &modfiles.Files{Dir: t.TempDir()}
	mods, _, err := a.Extract(t.TempDir(), map[string]string{name: "both"}, files)
	if err != nil || len(mods) != 1 || mods[0].FileName != name {
		t.Fatalf("mods=%+v err=%v", mods, err)
	}
	c := profile.Configuration{Name: "Imported", MinecraftVersion: "1.21.1", Loader: "neoforge", LoaderVersion: "21.1.1", Image: "itzg/minecraft-server:java21", MemoryMB: 4096, Mods: mods}
	var exported bytes.Buffer
	if err = Build(context.Background(), &exported, store.Profile{ID: "imported", Revision: 1, Configuration: c}, files); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(exported.Bytes()), int64(exported.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range z.File {
		if entry.Name == "minecraft/mods/"+name {
			return
		}
	}
	t.Fatal("original mod filename missing from exported instance")
}
func jarBytes(t *testing.T) []byte {
	t.Helper()
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	w, err := z.Create("META-INF/neoforge.mods.toml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("mod"))
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

var packJSON = []byte(`{"formatVersion":1,"components":[{"uid":"net.minecraft","version":"1.21.1"},{"uid":"net.neoforged","version":"21.1.1"}]}`)

func TestImportPreviewAndExtraction(t *testing.T) {
	for _, root := range []string{"minecraft/", ".minecraft/"} {
		t.Run(root, func(t *testing.T) {
			file := archiveFile(t, map[string][]byte{"mmc-pack.json": packJSON, root + "mods/shared.jar": jarBytes(t), root + "saves/Мой мир/level.dat": []byte("world data"), root + "saves/Мой мир/region/r.0.0.mca": []byte("region"), root + "saves/world-1/level.dat": []byte("other"), root + "config/example.toml": []byte("settings"), root + "screenshots/screenshot.png": []byte("ignored")})
			a, err := OpenImport(file)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			if a.Preview.MinecraftVersion != "1.21.1" || a.Preview.LoaderVersion != "21.1.1" || len(a.Preview.Mods) != 1 || len(a.Preview.Worlds) != 2 {
				t.Fatalf("preview: %+v", a.Preview)
			}
			mapping := map[string]string{}
			for _, w := range a.Preview.Worlds {
				mapping[w.Original] = w.Name
			}
			if mapping["world-1"] != "world-1" || mapping["Мой мир"] != "world-2" {
				t.Fatal(mapping)
			}
			dest := t.TempDir()
			files := &modfiles.Files{Dir: t.TempDir()}
			if _, _, err = a.Extract(dest, map[string]string{}, files); err == nil {
				t.Fatal("missing side accepted")
			}
			mods, worlds, err := a.Extract(dest, map[string]string{"shared.jar": "both"}, files)
			if err != nil {
				t.Fatal(err)
			}
			if len(mods) != 1 || mods[0].Side != "both" || len(worlds) != 2 {
				t.Fatal(mods, worlds)
			}
			for name, want := range map[string]string{"world-2/level.dat": "world data", "world-2/region/r.0.0.mca": "region", "world-1/level.dat": "other", "config/example.toml": "settings"} {
				b, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(name)))
				if err != nil || string(b) != want {
					t.Fatalf("%s: %q %v", name, b, err)
				}
			}
			if _, err = os.Stat(filepath.Join(dest, "screenshots")); !os.IsNotExist(err) {
				t.Fatal("unexpected screenshots")
			}
		})
	}
}

func TestImportRejectsUnsafeArchives(t *testing.T) {
	for _, tc := range []struct {
		name    string
		entries map[string][]byte
	}{
		{"traversal", map[string][]byte{"mmc-pack.json": packJSON, "minecraft/saves/../../escape": []byte("x")}},
		{"case collision", map[string][]byte{"mmc-pack.json": packJSON, "minecraft/mods/a.jar": jarBytes(t), "minecraft/mods/A.jar": jarBytes(t)}},
		{"unsupported loader", map[string][]byte{"mmc-pack.json": []byte(strings.Replace(string(packJSON), "net.neoforged", "net.fabricmc.fabric-loader", 1))}},
		{"missing pack", map[string][]byte{"minecraft/saves/world/level.dat": []byte("x")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, err := OpenImport(archiveFile(t, tc.entries))
			if err == nil {
				a.Close()
				t.Fatal("invalid archive accepted")
			}
		})
	}
}
