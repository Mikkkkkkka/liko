package docker

import (
	"context"
	"errors"
	"strings"
	"testing"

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
