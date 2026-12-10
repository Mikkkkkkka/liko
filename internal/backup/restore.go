package backup

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"liko/internal/profile"
	"liko/internal/store"
)

func (s *Service) Restore(ctx context.Context, backupID, newID string, actor int64) error {
	file, err := s.Path(backupID)
	if err != nil {
		return err
	}
	z, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer z.Close()
	stage, err := os.MkdirTemp(s.Dir, ".restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	var manifest Manifest
	found := false
	seen := map[string]bool{}
	var total uint64
	for _, f := range z.File {
		name := f.Name
		if name == "" || strings.Contains(name, `\`) || strings.HasPrefix(name, "/") || path.Clean(name) != name || strings.HasPrefix(name, "../") || seen[name] {
			return errors.New("небезопасный путь или повтор файла в архиве")
		}
		seen[name] = true
		if f.FileInfo().Mode()&os.ModeType != 0 {
			return errors.New("архив содержит неподдерживаемый тип файла")
		}
		if f.UncompressedSize64 > (100<<30)-total {
			return errors.New("архив слишком велик")
		}
		total += f.UncompressedSize64
		if name == "manifest.json" {
			if f.UncompressedSize64 > 4<<20 {
				return errors.New("описание копии слишком велико")
			}
			r, err := f.Open()
			if err != nil {
				return err
			}
			err = json.NewDecoder(r).Decode(&manifest)
			r.Close()
			if err != nil {
				return err
			}
			found = true
			continue
		}
		if !strings.HasPrefix(name, "data/") && !strings.HasPrefix(name, "mods/") {
			return errors.New("неизвестный файл в архиве")
		}
		if strings.HasPrefix(name, "mods/") {
			hash := strings.TrimSuffix(strings.TrimPrefix(name, "mods/"), ".jar")
			if name != "mods/"+hash+".jar" {
				return errors.New("неверное имя мода")
			}
			if _, err = s.Mods.Path(hash); err != nil {
				return err
			}
		}
		if !filepath.IsLocal(filepath.FromSlash(name)) {
			return errors.New("неверный путь")
		}
		dest := filepath.Join(stage, filepath.FromSlash(name))
		if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			return err
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		in, err := f.Open()
		if err != nil {
			out.Close()
			return err
		}
		_, err = io.Copy(out, in)
		in.Close()
		closeErr := out.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	if !found || manifest.Version != 1 || len(manifest.Profile.Revisions) == 0 || manifest.Profile.CurrentRevision != len(manifest.Profile.Revisions) {
		return errors.New("неверное описание резервной копии")
	}
	for _, c := range manifest.Profile.Revisions {
		if _, err = profile.New(newID, c); err != nil {
			return err
		}
		for _, mod := range c.Mods {
			modPath := filepath.Join(stage, "mods", mod.SHA256+".jar")
			in, err := os.Open(modPath)
			if err != nil {
				return fmt.Errorf("файл мода отсутствует: %s", mod.FileName)
			}
			hash, err := s.Mods.Put(in)
			in.Close()
			if err != nil {
				return err
			}
			if hash != mod.SHA256 {
				return errors.New("контрольная сумма мода не совпадает")
			}
			if _, err = s.Mods.Verify(hash); err != nil {
				return err
			}
		}
	}
	if _, err = s.Store.SnapshotProfile(ctx, newID); err == nil {
		return store.ErrConflict
	} else if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	data := filepath.Join(stage, "data")
	if err = os.MkdirAll(data, 0700); err != nil {
		return err
	}
	current := manifest.Profile.Revisions[manifest.Profile.CurrentRevision-1]
	return s.Docker.RestoreProfileData(ctx, newID, current.Image, data, func() error { return s.Store.RestoreProfile(ctx, actor, newID, manifest.Profile) })
}
