package prism

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"liko/internal/modfiles"
	"liko/internal/profile"
	"liko/internal/store"
)

func TestBuildIncludesOnlyClientFilesAndVersions(t *testing.T) {
	var jar bytes.Buffer
	z := zip.NewWriter(&jar)
	w, err := z.Create("META-INF/mods.toml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write([]byte("test mod")); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	files := &modfiles.Files{Dir: t.TempDir()}
	hash, err := files.Put(bytes.NewReader(jar.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	p := store.Profile{ID: "friends", Revision: 2, Configuration: profile.Configuration{Name: "Friends", MinecraftVersion: "1.21.1", Loader: "neoforge", LoaderVersion: "21.1.1", Image: "itzg/minecraft-server:java21", MemoryMB: 4096, Mods: []profile.Mod{{FileName: "server.jar", SHA256: hash, Side: "server"}, {FileName: "both.jar", SHA256: hash, Side: "both"}, {FileName: "client.jar", SHA256: hash, Side: "client"}}}}
	var out bytes.Buffer
	if err = Build(context.Background(), &out, p, files); err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]byte{}
	for _, f := range reader.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		got[f.Name] = content
	}
	if len(got) != 4 || !bytes.Equal(got["minecraft/mods/client.jar"], jar.Bytes()) || !bytes.Equal(got["minecraft/mods/both.jar"], jar.Bytes()) {
		t.Fatalf("unexpected entries: %v", got)
	}
	if !strings.Contains(string(got["instance.cfg"]), "name=Liko friends r2") {
		t.Fatal(string(got["instance.cfg"]))
	}
	var manifest struct {
		Components []struct {
			UID     string `json:"uid"`
			Version string `json:"version"`
		} `json:"components"`
	}
	if err = json.Unmarshal(got["mmc-pack.json"], &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Components) != 2 || manifest.Components[0].Version != "1.21.1" || manifest.Components[1].UID != "net.neoforged" || manifest.Components[1].Version != "21.1.1" {
		t.Fatalf("bad manifest: %+v", manifest)
	}
	if _, exists := got["minecraft/mods/server.jar"]; exists {
		t.Fatal("server mod included")
	}
}
