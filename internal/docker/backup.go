package docker

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

func validHelperID(id string) bool {
	return len(id) >= 12 && len(id) <= 64 && strings.Trim(id, "0123456789abcdef") == ""
}
func validBackupImage(image string) bool {
	return strings.HasPrefix(image, "itzg/minecraft-server:") && !strings.ContainsAny(image, " \t\r\n")
}

func (m *Manager) CopyProfileData(ctx context.Context, id, image, dest string, done func() error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !validBackupImage(image) {
		return errors.New("недопустимый образ")
	}
	if err := m.recoverPrevious(ctx); err != nil {
		return err
	}
	current, err := m.inspect(ctx)
	if err != nil {
		return err
	}
	if current != nil && current.State.Running {
		return errors.New("останови сервер перед созданием резервной копии")
	}
	volume := profileVolume(id)
	active, err := m.runner.Run(ctx, "ps", "-q", "--filter", "volume="+volume)
	if err != nil {
		return err
	}
	if strings.TrimSpace(active) != "" {
		return errors.New("volume используется работающим контейнером")
	}
	list, err := m.runner.Run(ctx, "volume", "ls", "-q", "--filter", "name=^"+volume+"$")
	if err != nil {
		return err
	}
	found := false
	for _, v := range strings.Fields(list) {
		if v == volume {
			found = true
			break
		}
	}
	if found {
		cid, err := m.runner.Run(ctx, "create", "--mount", "type=volume,source="+volume+",target=/data,readonly", "--entrypoint", "/bin/true", image)
		if err != nil {
			return err
		}
		cid = strings.TrimSpace(cid)
		if !validHelperID(cid) {
			return errors.New("Docker вернул неверный идентификатор временного контейнера")
		}
		defer func() {
			cleanup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			_, _ = m.runner.Run(cleanup, "rm", cid)
		}()
		if _, err = m.runner.Run(ctx, "cp", cid+":/data/.", dest); err != nil {
			return fmt.Errorf("не удалось прочитать данные профиля: %w", err)
		}
	}
	return done()
}

func (m *Manager) RestoreProfileData(ctx context.Context, id, image, source string, done func() error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !validBackupImage(image) {
		return errors.New("недопустимый образ")
	}
	if err := m.recoverPrevious(ctx); err != nil {
		return err
	}
	current, err := m.inspect(ctx)
	if err != nil {
		return err
	}
	if current != nil && current.State.Running {
		return errors.New("останови сервер перед восстановлением")
	}
	volume := profileVolume(id)
	list, err := m.runner.Run(ctx, "volume", "ls", "-q", "--filter", "name=^"+volume+"$")
	if err != nil {
		return err
	}
	for _, v := range strings.Fields(list) {
		if v == volume {
			return errors.New("volume целевого профиля уже существует")
		}
	}
	cid, err := m.runner.Run(ctx, "create", "--mount", "type=volume,source="+volume+",target=/data,volume-nocopy", "--entrypoint", "/bin/true", image)
	if err != nil {
		return err
	}
	cid = strings.TrimSpace(cid)
	if !validHelperID(cid) {
		return errors.New("неверный идентификатор временного контейнера")
	}
	completed := false
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if _, err := m.runner.Run(cleanup, "rm", cid); err == nil && !completed {
			_, _ = m.runner.Run(cleanup, "volume", "rm", volume)
		}
	}()
	if _, err = m.runner.Run(ctx, "cp", source+string(os.PathSeparator)+".", cid+":/data"); err != nil {
		return fmt.Errorf("не удалось восстановить данные в новый volume: %w", err)
	}
	if err = done(); err != nil {
		return err
	}
	completed = true
	return nil
}
