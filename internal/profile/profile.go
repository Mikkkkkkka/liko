// Package profile contains the rules for profile configuration revisions.
package profile

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrConflict = errors.New("profile revision has changed")
	ErrInvalid  = errors.New("invalid profile configuration")
	safeVersion = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)
)

// Configuration describes files and settings belonging to one revision.
type Configuration struct {
	Name             string `json:"name"`
	MinecraftVersion string `json:"minecraftVersion"`
	Loader           string `json:"loader"`
	LoaderVersion    string `json:"loaderVersion"`
	Image            string `json:"image"`
	MemoryMB         int    `json:"memoryMb"`
	GameMode         string `json:"gameMode"`
	Difficulty       string `json:"difficulty"`
	MaxPlayers       int    `json:"maxPlayers"`
	PVP              bool   `json:"pvp"`
	MOTD             string `json:"motd"`
	Mods             []Mod  `json:"mods"`
}

type Mod struct {
	FileName string `json:"fileName"`
	SHA256   string `json:"sha256"`
	Side     string `json:"side"`
}

// ValidModFilename accepts portable single-component JAR names, including the
// punctuation and Unicode commonly used by mod authors.
func ValidModFilename(name string) bool {
	if len(name) > 255 || len(name) <= len(".jar") || !utf8.ValidString(name) ||
		strings.HasPrefix(name, ".") || strings.ContainsAny(name, `/\:*?"<>|`) ||
		!strings.EqualFold(name[len(name)-4:], ".jar") {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return false
		}
	}
	// Device names are reserved even when followed by an extension on Windows.
	base := strings.TrimRight(strings.SplitN(name, ".", 2)[0], " ")
	base = strings.ToUpper(base)
	if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" ||
		(len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '1' && base[3] <= '9') {
		return false
	}
	return true
}

type Revision struct {
	Number        int           `json:"number"`
	Configuration Configuration `json:"configuration"`
}

// Profile contains a sequence of immutable snapshots. Changes append a revision.
type Profile struct {
	ID        string `json:"id"`
	revisions []Revision
}

func New(id string, config Configuration) (*Profile, error) {
	if !safeVersion.MatchString(id) {
		return nil, fmt.Errorf("%w: profile ID", ErrInvalid)
	}
	if err := config.Validate(); err != nil {
		return nil, err
	}
	return &Profile{ID: id, revisions: []Revision{{Number: 1, Configuration: clone(config)}}}, nil
}

func (p *Profile) Current() Revision {
	r := p.revisions[len(p.revisions)-1]
	r.Configuration = clone(r.Configuration)
	return r
}

func (p *Profile) Revision(number int) (Revision, bool) {
	if number < 1 || number > len(p.revisions) {
		return Revision{}, false
	}
	r := p.revisions[number-1]
	r.Configuration = clone(r.Configuration)
	return r, true
}

// Update requires the caller's last-seen revision to prevent lost updates.
// Concurrent callers must synchronize access to the profile.
func (p *Profile) Update(expected int, config Configuration) (Revision, error) {
	if expected != len(p.revisions) {
		return Revision{}, ErrConflict
	}
	if err := config.Validate(); err != nil {
		return Revision{}, err
	}
	r := Revision{Number: expected + 1, Configuration: clone(config)}
	p.revisions = append(p.revisions, r)
	return p.Current(), nil
}

func (c Configuration) Validate() error {
	if strings.TrimSpace(c.Name) == "" || len(c.Name) > 128 {
		return fmt.Errorf("%w: name", ErrInvalid)
	}
	if !safeVersion.MatchString(c.MinecraftVersion) || !safeVersion.MatchString(c.LoaderVersion) {
		return fmt.Errorf("%w: version", ErrInvalid)
	}
	if c.Loader != "neoforge" {
		return fmt.Errorf("%w: unsupported loader", ErrInvalid)
	}
	if strings.TrimSpace(c.Image) == "" || len(c.Image) > 255 {
		return fmt.Errorf("%w: image", ErrInvalid)
	}
	if c.MemoryMB < 512 || c.MemoryMB > 262144 {
		return fmt.Errorf("%w: memory", ErrInvalid)
	}
	if c.GameMode != "" && c.GameMode != "survival" && c.GameMode != "creative" && c.GameMode != "adventure" && c.GameMode != "spectator" {
		return fmt.Errorf("%w: game mode", ErrInvalid)
	}
	if c.Difficulty != "" && c.Difficulty != "peaceful" && c.Difficulty != "easy" && c.Difficulty != "normal" && c.Difficulty != "hard" {
		return fmt.Errorf("%w: difficulty", ErrInvalid)
	}
	if c.MaxPlayers < 0 || c.MaxPlayers > 1000 || len(c.MOTD) > 1024 {
		return fmt.Errorf("%w: server settings", ErrInvalid)
	}
	seen := make(map[string]bool)
	for _, mod := range c.Mods {
		name := mod.FileName
		if !ValidModFilename(name) {
			return fmt.Errorf("%w: mod filename", ErrInvalid)
		}
		if seen[strings.ToLower(name)] {
			return fmt.Errorf("%w: duplicate mod filename", ErrInvalid)
		}
		seen[strings.ToLower(name)] = true
		if len(mod.SHA256) != 64 || strings.Trim(mod.SHA256, "0123456789abcdef") != "" {
			return fmt.Errorf("%w: mod checksum", ErrInvalid)
		}
		if mod.Side != "client" && mod.Side != "server" && mod.Side != "both" {
			return fmt.Errorf("%w: mod side", ErrInvalid)
		}
	}
	return nil
}

func clone(c Configuration) Configuration {
	c.Mods = append([]Mod(nil), c.Mods...)
	return c
}
