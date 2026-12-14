package docker

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"liko/internal/modfiles"
	"liko/internal/profile"
	"liko/internal/store"
)

type fakeRunner struct {
	commands []string
	exists   bool
	owned    bool
	fail     string
	previous bool
}

func TestApplyCopiesOnlyServerAndSharedMods(t *testing.T) {
	var data bytes.Buffer
	archive := zip.NewWriter(&data)
	f, err := archive.Create("META-INF/mods.toml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write([]byte("mod")); err != nil {
		t.Fatal(err)
	}
	if err = archive.Close(); err != nil {
		t.Fatal(err)
	}
	files := &modfiles.Files{Dir: t.TempDir()}
	hash, err := files.Put(bytes.NewReader(data.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	p := testProfile()
	sharedName := "CameraOverhaul-v2.0.6-neoforge+mc[1.21.0-1.21.1].jar"
	p.Configuration.Mods = []profile.Mod{{FileName: "server.jar", SHA256: hash, Side: "server"}, {FileName: sharedName, SHA256: hash, Side: "both"}, {FileName: "client.jar", SHA256: hash, Side: "client"}}
	runner := &fakeRunner{}
	if err = NewWithMods(runner, files).Apply(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(runner.commands, "\n")
	if !strings.Contains(joined, "target=/data/mods,volume-nocopy") || !strings.Contains(joined, "/data/mods/server.jar") || !strings.Contains(joined, "/data/mods/"+sharedName) || strings.Contains(joined, "/data/mods/client.jar") {
		t.Fatal(joined)
	}
	if !strings.Contains(joined, "--entrypoint /bin/chown itzg/minecraft-server:java21 -R 1000:1000 /mods") {
		t.Fatal("missing permission setup:", joined)
	}
}

func TestApplyRestoresPreviousContainerIfModPermissionsFail(t *testing.T) {
	runner := &fakeRunner{exists: true, owned: true, fail: "run"}
	m := NewWithMods(runner, &modfiles.Files{Dir: t.TempDir()})
	if err := m.Apply(context.Background(), testProfile()); err == nil {
		t.Fatal("expected permission setup failure")
	}
	joined := strings.Join(runner.commands, "\n")
	if !strings.Contains(joined, "rm liko-minecraft\n") || !strings.Contains(joined, "volume rm liko-mods-") || !strings.Contains(joined, "rename liko-minecraft-previous liko-minecraft") || strings.Contains(joined, "start liko-minecraft") {
		t.Fatal(joined)
	}
}

func (f *fakeRunner) Run(_ context.Context, args ...string) (string, error) {
	cmd := strings.Join(args, " ")
	f.commands = append(f.commands, cmd)
	if strings.HasPrefix(cmd, f.fail) && f.fail != "" {
		return "", errors.New("failure")
	}
	if strings.HasPrefix(cmd, "container ls") {
		if strings.Contains(cmd, "liko-minecraft-previous") {
			if f.previous {
				return "previous-id", nil
			}
			return "", nil
		}
		if f.exists {
			return "abc", nil
		}
		return "", nil
	}
	if args[0] == "inspect" {
		if args[1] == "liko-minecraft-previous" {
			return `[{"Config":{"Labels":{"org.liko.managed":"true"}},"State":{"Running":false,"Status":"exited"}}]`, nil
		}
		if f.owned {
			return `[{"Config":{"Labels":{"org.liko.managed":"true"}},"State":{"Running":true,"Status":"running"}}]`, nil
		}
		return `[{"Config":{"Labels":{}},"State":{"Running":true,"Status":"running"}}]`, nil
	}
	return "", nil
}
func testProfile() store.Profile {
	return store.Profile{ID: "friends", Revision: 1, Configuration: profile.Configuration{Image: "itzg/minecraft-server:java21", MinecraftVersion: "1.21.1", LoaderVersion: "21.1.1", MemoryMB: 4096}}
}
func TestRefusesUnownedContainer(t *testing.T) {
	f := &fakeRunner{exists: true}
	err := New(f).Stop(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
	for _, command := range f.commands {
		if strings.HasPrefix(command, "stop ") {
			t.Fatal(f.commands)
		}
	}
}

func TestRecoverPreviousContainer(t *testing.T) {
	f := &fakeRunner{previous: true}
	m := New(f)
	if err := m.recoverPrevious(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.commands[len(f.commands)-1] != "rename liko-minecraft-previous liko-minecraft" {
		t.Fatal(f.commands)
	}
}
func TestRecoveryKeepsBothContainers(t *testing.T) {
	f := &fakeRunner{previous: true, exists: true, owned: true}
	m := New(f)
	if err := m.recoverPrevious(context.Background()); err == nil {
		t.Fatal("expected conflict")
	}
	for _, cmd := range f.commands {
		if strings.HasPrefix(cmd, "rm ") || strings.HasPrefix(cmd, "rename ") {
			t.Fatal(f.commands)
		}
	}
}
func TestPullFailureDoesNotStopServer(t *testing.T) {
	f := &fakeRunner{exists: true, owned: true, fail: "pull"}
	if err := New(f).Apply(context.Background(), testProfile()); err == nil {
		t.Fatal("expected error")
	}
	for _, c := range f.commands {
		if strings.HasPrefix(c, "stop ") {
			t.Fatal(f.commands)
		}
	}
}
func TestFailedCreateRestoresPreviousName(t *testing.T) {
	f := &fakeRunner{exists: true, owned: true, fail: "create"}
	if err := New(f).Apply(context.Background(), testProfile()); err == nil {
		t.Fatal("expected error")
	}
	last := f.commands[len(f.commands)-1]
	if last != "rename liko-minecraft-previous liko-minecraft" {
		t.Fatal(f.commands)
	}
}
