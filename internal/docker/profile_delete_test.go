package docker

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type profileDeleteRunner struct {
	commands   []string
	profile    string
	running    bool
	inUse      bool
	volume     bool
	failRemove bool
}

func (f *profileDeleteRunner) Run(_ context.Context, args ...string) (string, error) {
	cmd := strings.Join(args, " ")
	f.commands = append(f.commands, cmd)
	switch args[0] {
	case "container":
		if strings.Contains(cmd, "liko-minecraft-previous") || f.profile == "" {
			return "", nil
		}
		return "id", nil
	case "inspect":
		v := []map[string]any{{"Config": map[string]any{"Labels": map[string]string{"org.liko.managed": "true", "org.liko.profile": f.profile}}, "State": map[string]any{"Running": f.running}}}
		b, _ := json.Marshal(v)
		return string(b), nil
	case "ps":
		if f.inUse {
			return "other", nil
		}
		return "", nil
	case "volume":
		if args[1] == "ls" && f.volume {
			return profileVolume("target"), nil
		}
		if args[1] == "rm" && f.failRemove {
			return "", errors.New("busy")
		}
	}
	return "", nil
}
func TestDeleteProfileProtectsRunningAndOtherVolumes(t *testing.T) {
	for _, tc := range []struct {
		name, profile                            string
		running, inUse, volume, fail, wantCommit bool
	}{
		{"running target", "target", true, false, true, false, false},
		{"volume in use", "other", true, true, true, false, false},
		{"volume error", "target", false, false, true, true, false},
		{"stopped target", "target", false, false, true, false, true},
		{"other profile", "other", true, false, true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &profileDeleteRunner{profile: tc.profile, running: tc.running, inUse: tc.inUse, volume: tc.volume, failRemove: tc.fail}
			committed := false
			err := New(r).DeleteProfile(context.Background(), "target", func() error { return nil }, func() error { committed = true; return nil })
			if (err == nil) != tc.wantCommit || committed != tc.wantCommit {
				t.Fatalf("err=%v committed=%v commands=%v", err, committed, r.commands)
			}
			for _, cmd := range r.commands {
				if strings.HasPrefix(cmd, "volume rm ") && cmd != "volume rm "+profileVolume("target") {
					t.Fatal(r.commands)
				}
				if tc.profile == "other" && cmd == "rm "+containerName {
					t.Fatal("removed another profile's container")
				}
			}
		})
	}
}
