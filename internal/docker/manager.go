// Package docker manages the single container owned by Liko.
package docker

import (
	"context"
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
	Error     string `json:"error,omitempty"`
}
type Manager struct {
	mu     sync.Mutex
	runner Runner
}

func New(r Runner) *Manager { return &Manager{runner: r} }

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
	return Status{Available: true, State: i.State.Status, ProfileID: i.Config.Labels["org.liko.profile"], Revision: i.Config.Labels["org.liko.revision"], Health: health}, nil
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
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.recoverPrevious(ctx); err != nil {
		return err
	}
	if !strings.HasPrefix(p.Configuration.Image, "itzg/minecraft-server:") || strings.ContainsAny(p.Configuration.Image, " \t\r\n") {
		return errors.New("разрешены только образы itzg/minecraft-server с явным тегом")
	}
	if len(p.Configuration.Mods) > 0 {
		return errors.New("управление файлами модов ещё не реализовано")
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
	args := []string{"create", "--name", containerName, "--label", label + "=true", "--label", "org.liko.profile=" + p.ID, "--label", "org.liko.revision=" + strconv.Itoa(p.Revision), "--mount", "type=volume,source=" + volume + ",target=/data", "-p", "25565:25565", "-e", "EULA=TRUE", "-e", "TYPE=NEOFORGE", "-e", "VERSION=" + c.MinecraftVersion, "-e", "NEOFORGE_VERSION=" + c.LoaderVersion, "-e", "MEMORY=" + strconv.Itoa(c.MemoryMB) + "M", "-e", "MODE=" + c.GameMode, "-e", "DIFFICULTY=" + c.Difficulty, "-e", "MAX_PLAYERS=" + strconv.Itoa(c.MaxPlayers), "-e", "PVP=" + strconv.FormatBool(c.PVP), "-e", "MOTD=" + c.MOTD, c.Image}
	if _, err = m.runner.Run(ctx, args...); err != nil {
		if old != nil {
			if _, restoreErr := m.runner.Run(ctx, "rename", containerName+"-previous", containerName); restoreErr != nil {
				return errors.Join(err, fmt.Errorf("не удалось вернуть прежний контейнер: %w", restoreErr))
			}
		}
		return err
	}
	if _, err = m.runner.Run(ctx, "start", containerName); err != nil {
		if _, removeErr := m.runner.Run(ctx, "rm", containerName); removeErr != nil {
			return errors.Join(err, fmt.Errorf("не удалось удалить незапущенный контейнер: %w", removeErr))
		}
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
	}
	return nil
}
func TimeoutContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 15*time.Minute)
}
