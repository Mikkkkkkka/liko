package profile

import (
	"errors"
	"strings"
	"testing"
)

func config() Configuration {
	return Configuration{Name: "Friends", MinecraftVersion: "1.21.1", Loader: "neoforge", LoaderVersion: "21.1.1", Image: "itzg/minecraft-server:java21", MemoryMB: 4096, Mods: []Mod{{FileName: "example.jar", SHA256: strings.Repeat("a", 64), Side: "both"}}}
}

func TestRevisionsAreIndependentAndRejectStaleUpdates(t *testing.T) {
	c := config()
	p, err := New("friends", c)
	if err != nil {
		t.Fatal(err)
	}
	c.Mods[0].FileName = "changed.jar"
	if got := p.Current().Configuration.Mods[0].FileName; got != "example.jar" {
		t.Fatalf("input changed snapshot: %s", got)
	}
	r, err := p.Update(1, c)
	if err != nil || r.Number != 2 {
		t.Fatalf("update: %+v, %v", r, err)
	}
	r.Configuration.Mods[0].FileName = "external.jar"
	if got := p.Current().Configuration.Mods[0].FileName; got != "changed.jar" {
		t.Fatalf("return value changed snapshot: %s", got)
	}
	old, ok := p.Revision(1)
	if !ok || old.Configuration.Mods[0].FileName != "example.jar" {
		t.Fatal("old revision changed")
	}
	if _, err := p.Update(1, c); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
}

func TestRejectInvalidMods(t *testing.T) {
	for _, filename := range []string{"../evil.jar", `..\evil.jar`, ".hidden.jar", "file.zip"} {
		c := config()
		c.Mods[0].FileName = filename
		if _, err := New("test", c); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q accepted", filename)
		}
	}
	c := config()
	c.Mods = append(c.Mods, c.Mods[0])
	if _, err := New("test", c); !errors.Is(err, ErrInvalid) {
		t.Error("duplicate accepted")
	}
}
