// Package docker manages the single container owned by Liko.
package docker

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"liko/internal/modfiles"
	"liko/internal/store"
)

const containerName = "liko-minecraft"
const label = "org.liko.managed"

type Runner interface {
	Run(context.Context, ...string) (string, error)
}
type CLI struct{}

func (CLI) Run(ctx context.Context, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("docker %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

type Status struct {
	Available bool   `json:"available"`
	State     string `json:"state"`
	ProfileID string `json:"profileId,omitempty"`
	Revision  string `json:"revision,omitempty"`
	Health    string `json:"health,omitempty"`
	World     string `json:"world,omitempty"`
	Error     string `json:"error,omitempty"`
}
type Manager struct {
	mu     sync.Mutex
	runner Runner
	mods   *modfiles.Files
}

func New(r Runner) *Manager                               { return &Manager{runner: r} }
func NewWithMods(r Runner, mods *modfiles.Files) *Manager { return &Manager{runner: r, mods: mods} }

type inspection struct {
	Config struct {
		Labels map[string]string `json:"Labels"`
	} `json:"Config"`
	State struct {
		Status  string `json:"Status"`
		Running bool   `json:"Running"`
		Health  *struct {
			Status string `json:"Status"`
		} `json:"Health"`
	} `json:"State"`
}

func (m *Manager) inspect(ctx context.Context) (*inspection, error) {
	return m.inspectName(ctx, containerName)
}
func (m *Manager) inspectName(ctx context.Context, name string) (*inspection, error) {
	out, err := m.runner.Run(ctx, "container", "ls", "-a", "--filter", "name=^/"+name+"$", "--format", "{{.ID}}")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(out) == "" {
		return nil, nil
	}
	out, err = m.runner.Run(ctx, "inspect", name)
	if err != nil {
		return nil, err
	}
	var values []inspection
	if err = json.Unmarshal([]byte(out), &values); err != nil || len(values) != 1 {
		return nil, errors.New("не удалось прочитать состояние контейнера")
	}
	if values[0].Config.Labels[label] != "true" {
		return nil, errors.New("имя контейнера liko-minecraft занято другим приложением")
	}
	return &values[0], nil
}
func (m *Manager) Status(ctx context.Context) (Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status(ctx)
}
func (m *Manager) status(ctx context.Context) (Status, error) {
	i, err := m.inspect(ctx)
	if err != nil {
		return Status{}, err
	}
	if i == nil {
		return Status{Available: true, State: "stopped"}, nil
	}
	health := "unknown"
	if i.State.Health != nil {
		health = i.State.Health.Status
	}
	world := i.Config.Labels["org.liko.world"]
	if world == "" {
		world = "world"
	}
	return Status{Available: true, State: i.State.Status, ProfileID: i.Config.Labels["org.liko.profile"], Revision: i.Config.Labels["org.liko.revision"], Health: health, World: world}, nil
}

// recoverPrevious restores the name when an interrupted switch left only the old container.
// If both exist, keep both for inspection and require explicit intervention.
func (m *Manager) recoverPrevious(ctx context.Context) error {
	previous, err := m.inspectName(ctx, containerName+"-previous")
	if err != nil {
		return err
	}
	if previous == nil {
		return nil
	}
	current, err := m.inspect(ctx)
	if err != nil {
		return err
	}
	if current != nil {
		return errors.New("обнаружены два контейнера Liko после прерванного переключения; проверь их перед повторной операцией")
	}
	if previous.State.Running {
		return errors.New("предыдущий контейнер неожиданно запущен; требуется ручная проверка")
	}
	_, err = m.runner.Run(ctx, "rename", containerName+"-previous", containerName)
	return err
}
func (m *Manager) Logs(ctx context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i, err := m.inspect(ctx)
	if err != nil {
		return "", err
	}
	if i == nil {
		return "", nil
	}
	return m.runner.Run(ctx, "logs", "--tail", "200", containerName)
}
func (m *Manager) Stop(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.recoverPrevious(ctx); err != nil {
		return err
	}
	i, err := m.inspect(ctx)
	if err != nil || i == nil {
		return err
	}
	if !i.State.Running {
		return nil
	}
	_, err = m.runner.Run(ctx, "stop", "--time", "120", containerName)
	return err
}

// Apply pulls the image before stopping the old container. Data is kept in a named volume.
func (m *Manager) Apply(ctx context.Context, p store.Profile) error {
	return m.ApplyWorld(ctx, p, store.World{Name: "world"})
}
func (m *Manager) ApplyWorld(ctx context.Context, p store.Profile, world store.World) error {
	return m.ApplyWorldChecked(ctx, p, world, nil)
}
func (m *Manager) ApplyWorldChecked(ctx context.Context, p store.Profile, world store.World, check func() error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if check != nil {
		if err := check(); err != nil {
			return err
		}
	}
	if err := m.recoverPrevious(ctx); err != nil {
		return err
	}
	if !strings.HasPrefix(p.Configuration.Image, "itzg/minecraft-server:") || strings.ContainsAny(p.Configuration.Image, " \t\r\n") {
		return errors.New("разрешены только образы itzg/minecraft-server с явным тегом")
	}
	modPaths := map[string]string{}
	for _, mod := range p.Configuration.Mods {
		if m.mods == nil {
			return errors.New("хранилище модов недоступно")
		}
		path, err := m.mods.Verify(mod.SHA256)
		if err != nil {
			return err
		}
		if mod.Side != "client" {
			modPaths[mod.FileName] = path
		}
	}
	modVolume := ""
	if m.mods != nil {
		var nonce [16]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return err
		}
		modVolume = "liko-mods-" + hex.EncodeToString(nonce[:])
	}
	old, err := m.inspect(ctx)
	if err != nil {
		return err
	}
	if _, err = m.runner.Run(ctx, "pull", p.Configuration.Image); err != nil {
		return err
	}
	if old != nil && old.State.Running {
		if _, err = m.runner.Run(ctx, "stop", "--time", "120", containerName); err != nil {
			return err
		}
	}
	// Retain the previous container until the new one has started.
	if old != nil {
		if _, err = m.runner.Run(ctx, "rename", containerName, containerName+"-previous"); err != nil {
			return err
		}
	}
	sum := sha256.Sum256([]byte(p.ID))
	volume := "liko-profile-" + hex.EncodeToString(sum[:16])
	c := p.Configuration
	args := []string{"create", "--name", containerName, "--label", label + "=true", "--label", "org.liko.profile=" + p.ID, "--label", "org.liko.revision=" + strconv.Itoa(p.Revision), "--label", "org.liko.world=" + world.Name, "--mount", "type=volume,source=" + volume + ",target=/data", "-p", "25565:25565", "-e", "EULA=TRUE", "-e", "TYPE=NEOFORGE", "-e", "LEVEL=" + world.Name, "-e", "SEED=" + world.Seed, "-e", "VERSION=" + c.MinecraftVersion, "-e", "NEOFORGE_VERSION=" + c.LoaderVersion, "-e", "MEMORY=" + strconv.Itoa(c.MemoryMB) + "M", "-e", "MODE=" + c.GameMode, "-e", "DIFFICULTY=" + c.Difficulty, "-e", "MAX_PLAYERS=" + strconv.Itoa(c.MaxPlayers), "-e", "PVP=" + strconv.FormatBool(c.PVP), "-e", "MOTD=" + c.MOTD, c.Image}
	if modVolume != "" {
		args = append(args[:len(args)-1], "--label", "org.liko.mods-volume="+modVolume, "--mount", "type=volume,source="+modVolume+",target=/data/mods,volume-nocopy", c.Image)
	}
	cleanupModVolume := func() {
		if modVolume != "" {
			_, _ = m.runner.Run(ctx, "volume", "rm", modVolume)
		}
	}
	if _, err = m.runner.Run(ctx, args...); err != nil {
		cleanupModVolume()
		if old != nil {
			if _, restoreErr := m.runner.Run(ctx, "rename", containerName+"-previous", containerName); restoreErr != nil {
				return errors.Join(err, fmt.Errorf("не удалось вернуть прежний контейнер: %w", restoreErr))
			}
		}
		return err
	}
	for name, path := range modPaths {
		if _, err = m.runner.Run(ctx, "cp", path, containerName+":/data/mods/"+name); err != nil {
			if _, removeErr := m.runner.Run(ctx, "rm", containerName); removeErr != nil {
				return errors.Join(err, removeErr)
			}
			cleanupModVolume()
			if old != nil {
				if _, restoreErr := m.runner.Run(ctx, "rename", containerName+"-previous", containerName); restoreErr != nil {
					return errors.Join(err, restoreErr)
				}
			}
			return fmt.Errorf("не удалось подготовить мод %s: %w", name, err)
		}
	}
	if modVolume != "" {
		// The image runs Minecraft as uid/gid 1000 by default. A fresh named
		// volume is root-owned, so mods such as Connector cannot create caches.
		if err = m.prepareModsVolume(ctx, modVolume, c.Image); err != nil {
			if _, removeErr := m.runner.Run(ctx, "rm", containerName); removeErr != nil {
				return errors.Join(err, fmt.Errorf("не удалось удалить незапущенный контейнер: %w", removeErr))
			}
			cleanupModVolume()
			if old != nil {
				if _, restoreErr := m.runner.Run(ctx, "rename", containerName+"-previous", containerName); restoreErr != nil {
					return errors.Join(err, fmt.Errorf("не удалось вернуть прежний контейнер: %w", restoreErr))
				}
			}
			return fmt.Errorf("не удалось настроить права каталога модов: %w", err)
		}
	}
	if _, err = m.runner.Run(ctx, "start", containerName); err != nil {
		if _, removeErr := m.runner.Run(ctx, "rm", containerName); removeErr != nil {
			return errors.Join(err, fmt.Errorf("не удалось удалить незапущенный контейнер: %w", removeErr))
		}
		cleanupModVolume()
		if old != nil {
			if _, restoreErr := m.runner.Run(ctx, "rename", containerName+"-previous", containerName); restoreErr != nil {
				return errors.Join(err, fmt.Errorf("не удалось вернуть прежний контейнер: %w", restoreErr))
			}
		}
		return err
	}
	if old != nil {
		if _, err = m.runner.Run(ctx, "rm", containerName+"-previous"); err != nil {
			return fmt.Errorf("новый контейнер запущен, но предыдущий не удалён: %w", err)
		}
		oldVolume := old.Config.Labels["org.liko.mods-volume"]
		if strings.HasPrefix(oldVolume, "liko-mods-") && len(oldVolume) == len("liko-mods-")+32 {
			if _, err = m.runner.Run(ctx, "volume", "rm", oldVolume); err != nil {
				return fmt.Errorf("новый контейнер запущен, но прежний volume модов не удалён: %w", err)
			}
		}
	}
	return nil
}

func (m *Manager) prepareModsVolume(ctx context.Context, volume, image string) error {
	_, err := m.runner.Run(ctx, "run", "--rm", "--network", "none", "--mount", "type=volume,source="+volume+",target=/mods", "--entrypoint", "/bin/chown", image, "-R", "1000:1000", "/mods")
	return err
}

func profileVolume(id string) string {
	sum := sha256.Sum256([]byte(id))
	return "liko-profile-" + hex.EncodeToString(sum[:16])
}

// DeleteWorld holds the same lock as server switches throughout validation and deletion.
func (m *Manager) DeleteWorld(ctx context.Context, id, name, image string, check, commit func() error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !store.ValidWorldName(name) {
		return errors.New("некорректное имя мира")
	}
	if !strings.HasPrefix(image, "itzg/minecraft-server:") || strings.ContainsAny(image, " \t\r\n") {
		return errors.New("недопустимый образ")
	}
	if err := check(); err != nil {
		return err
	}
	if err := m.recoverPrevious(ctx); err != nil {
		return err
	}
	current, err := m.inspect(ctx)
	if err != nil {
		return err
	}
	if current != nil && current.State.Running {
		return errors.New("останови сервер перед удалением мира")
	}
	volume := profileVolume(id)
	active, err := m.runner.Run(ctx, "ps", "-q", "--filter", "volume="+volume)
	if err != nil {
		return err
	}
	if strings.TrimSpace(active) != "" {
		return errors.New("volume используется работающим контейнером")
	}
	// An absent volume means the profile has never been launched. Never create it here.
	volumes, err := m.runner.Run(ctx, "volume", "ls", "-q", "--filter", "name=^"+volume+"$")
	if err != nil {
		return err
	}
	found := false
	for _, v := range strings.Fields(volumes) {
		if v == volume {
			found = true
			break
		}
	}
	if found {
		// The path is derived from a validated single path component and passed as an argument.
		_, err = m.runner.Run(ctx, "run", "--rm", "--network", "none", "--mount", "type=volume,source="+volume+",target=/data", "--entrypoint", "/bin/sh", image, "-c", `rm -rf -- "/data/$1"`, "liko-delete", name)
		if err != nil {
			return fmt.Errorf("не удалось удалить файлы мира: %w", err)
		}
	}
	if err = commit(); err != nil {
		return fmt.Errorf("файлы удалены, но не удалось обновить базу; повтори удаление: %w", err)
	}
	return nil
}
func TimeoutContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 15*time.Minute)
}
