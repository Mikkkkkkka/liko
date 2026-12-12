package backup

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"liko/internal/docker"
	"liko/internal/modfiles"
	"liko/internal/store"
)

type Service struct {
	Dir    string
	Store  *store.Store
	Docker *docker.Manager
	Mods   *modfiles.Files
}
type Manifest struct {
	Version   int                   `json:"version"`
	CreatedAt time.Time             `json:"createdAt"`
	Profile   store.ProfileSnapshot `json:"profile"`
}
type Entry struct {
	ID        string    `json:"id"`
	ProfileID string    `json:"profileId"`
	CreatedAt time.Time `json:"createdAt"`
	Size      int64     `json:"size"`
}

var backupID = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (s *Service) Path(id string) (string, error) {
	if !backupID.MatchString(id) {
		return "", errors.New("неверный идентификатор копии")
	}
	return filepath.Join(s.Dir, id+".zip"), nil
}

// Delete removes one archive without following symbolic links.
func (s *Service) Delete(id string) error {
	path, err := s.Path(id)
	if err != nil {
		return store.ErrNotFound
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return store.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("копия не является обычным файлом")
	}
	if err = os.Remove(path); errors.Is(err, os.ErrNotExist) {
		return store.ErrNotFound
	}
	return err
}
func (s *Service) Create(ctx context.Context, id string) (Entry, error) {
	profiles, err := s.Store.Profiles(ctx)
	if err != nil {
		return Entry{}, err
	}
	var image string
	for _, p := range profiles {
		if p.ID == id {
			image = p.Configuration.Image
			break
		}
	}
	if image == "" {
		return Entry{}, store.ErrNotFound
	}
	if err = os.MkdirAll(s.Dir, 0700); err != nil {
		return Entry{}, err
	}
	stage, err := os.MkdirTemp(s.Dir, ".stage-")
	if err != nil {
		return Entry{}, err
	}
	defer os.RemoveAll(stage)
	data := filepath.Join(stage, "data")
	if err = os.Mkdir(data, 0700); err != nil {
		return Entry{}, err
	}
	var token [16]byte
	if _, err = rand.Read(token[:]); err != nil {
		return Entry{}, err
	}
	identifier := hex.EncodeToString(token[:])
	final, _ := s.Path(identifier)
	tmp := filepath.Join(stage, "backup.zip")
	created := time.Now().UTC()
	err = s.Docker.CopyProfileData(ctx, id, image, data, func() error {
		snapshot, err := s.Store.SnapshotProfile(ctx, id)
		if err != nil {
			return err
		}
		manifest := Manifest{Version: 1, CreatedAt: created, Profile: snapshot}
		file, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		defer file.Close()
		z := zip.NewWriter(file)
		encoded, err := json.Marshal(manifest)
		if err != nil {
			return err
		}
		out, err := z.Create("manifest.json")
		if err != nil {
			return err
		}
		if _, err = out.Write(encoded); err != nil {
			return err
		}
		add := func(name, path string) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			source, err := os.Open(path)
			if err != nil {
				return err
			}
			defer source.Close()
			target, err := z.Create(name)
			if err != nil {
				return err
			}
			_, err = io.Copy(target, source)
			return err
		}
		err = filepath.WalkDir(data, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("неподдерживаемый тип файла: %s", path)
			}
			rel, err := filepath.Rel(data, path)
			if err != nil {
				return err
			}
			return add("data/"+filepath.ToSlash(rel), path)
		})
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, revision := range snapshot.Revisions {
			for _, mod := range revision.Mods {
				if seen[mod.SHA256] {
					continue
				}
				seen[mod.SHA256] = true
				path, err := s.Mods.Verify(mod.SHA256)
				if err != nil {
					return err
				}
				if err = add("mods/"+mod.SHA256+".jar", path); err != nil {
					return err
				}
			}
		}
		if err = z.Close(); err != nil {
			return err
		}
		return file.Close()
	})
	if err != nil {
		return Entry{}, err
	}
	if err = os.Rename(tmp, final); err != nil {
		return Entry{}, err
	}
	info, err := os.Stat(final)
	if err != nil {
		return Entry{}, err
	}
	return Entry{ID: identifier, ProfileID: id, CreatedAt: created, Size: info.Size()}, nil
}
func (s *Service) List() ([]Entry, error) {
	entries, err := os.ReadDir(s.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return []Entry{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Entry{}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".zip") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".zip")
		if !backupID.MatchString(id) || e.IsDir() {
			continue
		}
		path, _ := s.Path(id)
		z, err := zip.OpenReader(path)
		if err != nil {
			return nil, err
		}
		var manifest Manifest
		found := false
		for _, f := range z.File {
			if f.Name == "manifest.json" {
				r, err := f.Open()
				if err != nil {
					z.Close()
					return nil, err
				}
				err = json.NewDecoder(io.LimitReader(r, 4<<20)).Decode(&manifest)
				r.Close()
				if err != nil {
					z.Close()
					return nil, err
				}
				found = true
				break
			}
		}
		z.Close()
		if !found || manifest.Version != 1 {
			return nil, errors.New("повреждена резервная копия")
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		out = append(out, Entry{ID: id, ProfileID: manifest.Profile.ID, CreatedAt: manifest.CreatedAt, Size: info.Size()})
	}
	return out, nil
}
