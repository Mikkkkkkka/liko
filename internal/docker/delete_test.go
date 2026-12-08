package docker

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type deleteRunner struct {
	commands []string
	running  bool
	volume   bool
	failure  bool
}

func (f *deleteRunner) Run(_ context.Context, args ...string) (string, error) {
	cmd := strings.Join(args, " ")
	f.commands = append(f.commands, cmd)
	if args[0] == "ps" && f.running {
		return "other-container", nil
	}
	if args[0] == "volume" && f.volume {
		return profileVolume("example"), nil
	}
	if args[0] == "run" && f.failure {
		return "", errors.New("failed")
	}
	return "", nil
}
func TestDeleteWorldChecksVolumeAndFailure(t *testing.T) {
	for _, tc := range []struct {
		name       string
		runner     deleteRunner
		wantCommit bool
		wantRun    bool
	}{
		{"missing volume", deleteRunner{}, true, false},
		{"volume in use", deleteRunner{running: true, volume: true}, false, false},
		{"delete fails", deleteRunner{volume: true, failure: true}, false, true},
		{"delete succeeds", deleteRunner{volume: true}, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			committed := false
			m := New(&tc.runner)
			err := m.DeleteWorld(context.Background(), "example", "world1", "itzg/minecraft-server:java21", func() error { return nil }, func() error { committed = true; return nil })
			if (err == nil) != tc.wantCommit || committed != tc.wantCommit {
				t.Fatalf("err=%v committed=%v", err, committed)
			}
			ran := false
			for _, cmd := range tc.runner.commands {
				if strings.HasPrefix(cmd, "run ") {
					ran = true
				}
			}
			if ran != tc.wantRun {
				t.Fatal(tc.runner.commands)
			}
		})
	}
}
func TestDeleteWorldRejectsUnsafePath(t *testing.T) {
	f := &deleteRunner{}
	err := New(f).DeleteWorld(context.Background(), "example", "../world", "itzg/minecraft-server:java21", func() error { return nil }, func() error { return nil })
	if err == nil || len(f.commands) != 0 {
		t.Fatalf("err=%v commands=%v", err, f.commands)
	}
}
