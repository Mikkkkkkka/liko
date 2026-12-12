package docker

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var modsVolumeName = regexp.MustCompile(`^liko-mods-[0-9a-f]{32}$`)

// DeleteProfile serializes against start, world operations and backups.
func (m *Manager) DeleteProfile(ctx context.Context, id string, check, commit func() error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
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
	if current != nil && current.Config.Labels["org.liko.profile"] == id && current.State.Running {
		return errors.New("профиль запущен; останови сервер перед удалением")
	}
	volume := profileVolume(id)
	active, err := m.runner.Run(ctx, "ps", "-q", "--filter", "volume="+volume)
	if err != nil {
		return err
	}
	if strings.TrimSpace(active) != "" {
		return errors.New("данные профиля используются работающим контейнером")
	}
	var modVolume string
	if current != nil && current.Config.Labels["org.liko.profile"] == id {
		modVolume = current.Config.Labels["org.liko.mods-volume"]
		if _, err = m.runner.Run(ctx, "rm", containerName); err != nil {
			return fmt.Errorf("не удалось удалить остановленный контейнер: %w", err)
		}
	}
	list, err := m.runner.Run(ctx, "volume", "ls", "-q", "--filter", "name=^"+volume+"$")
	if err != nil {
		return err
	}
	for _, v := range strings.Fields(list) {
		if v == volume {
			if _, err = m.runner.Run(ctx, "volume", "rm", volume); err != nil {
				return fmt.Errorf("не удалось удалить volume профиля: %w", err)
			}
			break
		}
	}
	if modsVolumeName.MatchString(modVolume) {
		if _, err = m.runner.Run(ctx, "volume", "rm", modVolume); err != nil {
			return fmt.Errorf("данные профиля удалены, но не удалось удалить volume модов: %w", err)
		}
	}
	if err = commit(); err != nil {
		return fmt.Errorf("данные профиля удалены, но запись в базе осталась: %w", err)
	}
	return nil
}
