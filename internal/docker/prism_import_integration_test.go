package docker

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Set LIKO_DOCKER_INTEGRATION=1 to exercise Docker volume copying with a local image.
func TestImportVolumeRoundTrip(t *testing.T) {
	if os.Getenv("LIKO_DOCKER_INTEGRATION") != "1" {
		t.Skip("Docker integration test is opt-in")
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	id := "prism-test-" + hex.EncodeToString(nonce[:])
	ctx := context.Background()
	m := New(CLI{})
	source := t.TempDir()
	if err := os.Mkdir(filepath.Join(source, "world-1"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "world-1", "level.dat"), []byte("world content"), 0600); err != nil {
		t.Fatal(err)
	}
	committed := false
	if err := m.RestoreProfileData(ctx, id, "itzg/minecraft-server:java21", source, func() error { committed = true; return nil }); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := (CLI{}).Run(ctx, "volume", "rm", profileVolume(id)); err != nil {
			t.Error(err)
		}
	}()
	if !committed {
		t.Fatal("commit was not called")
	}
	dest := t.TempDir()
	if err := m.CopyProfileData(ctx, id, "itzg/minecraft-server:java21", dest, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dest, "world-1", "level.dat"))
	if err != nil || string(data) != "world content" {
		t.Fatalf("restored file: %q, %v", data, err)
	}
}

func TestDockerCopyModWithBrackets(t *testing.T) {
	if os.Getenv("LIKO_DOCKER_INTEGRATION") != "1" {
		t.Skip("Docker integration test is opt-in")
	}
	ctx := context.Background()
	cli := CLI{}
	id, err := cli.Run(ctx, "create", "--network", "none", "--entrypoint", "/bin/true", "itzg/minecraft-server:java21")
	if err != nil {
		t.Fatal(err)
	}
	id = strings.TrimSpace(id)
	if !validHelperID(id) {
		t.Fatalf("invalid container ID: %q", id)
	}
	defer func() {
		if _, err := cli.Run(ctx, "rm", id); err != nil {
			t.Error(err)
		}
	}()
	name := "CameraOverhaul-v2.0.6-neoforge+mc[1.21.0-1.21.1].jar"
	source := filepath.Join(t.TempDir(), "mod.jar")
	if err = os.WriteFile(source, []byte("mod contents"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = cli.Run(ctx, "cp", source, id+":/tmp/"+name); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "result.jar")
	if _, err = cli.Run(ctx, "cp", id+":/tmp/"+name, dest); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(dest)
	if err != nil || string(data) != "mod contents" {
		t.Fatalf("copied mod: %q, %v", data, err)
	}
}

func TestModsVolumeWritableByMinecraftUser(t *testing.T) {
	if os.Getenv("LIKO_DOCKER_INTEGRATION") != "1" {
		t.Skip("Docker integration test is opt-in")
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	volume := "liko-mods-test-" + hex.EncodeToString(nonce[:])
	ctx := context.Background()
	cli := CLI{}
	if _, err := cli.Run(ctx, "volume", "create", volume); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := cli.Run(ctx, "volume", "rm", volume); err != nil {
			t.Error(err)
		}
	}()
	m := New(cli)
	if err := m.prepareModsVolume(ctx, volume, "itzg/minecraft-server:java21"); err != nil {
		t.Fatal(err)
	}
	_, err := cli.Run(ctx, "run", "--rm", "--network", "none", "--user", "1000:1000", "--mount", "type=volume,source="+volume+",target=/mods", "--entrypoint", "/bin/sh", "itzg/minecraft-server:java21", "-c", "mkdir /mods/.connector && touch /mods/.connector/cache")
	if err != nil {
		t.Fatalf("Minecraft user cannot write Connector cache: %v", err)
	}
}
