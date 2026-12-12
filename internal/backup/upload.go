package backup

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"liko/internal/modfiles"
	"liko/internal/profile"
	"liko/internal/store"
)

// MaxArchiveBytes bounds uploaded and expanded archives to the restore limit.
const MaxArchiveBytes int64 = 100 << 30

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

// Upload validates a Liko backup completely before publishing it under a new ID.
func (s *Service) Upload(ctx context.Context, input io.Reader) (Entry, error) {
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return Entry{}, err
	}
	tmp, err := os.CreateTemp(s.Dir, ".upload-*.tmp")
	if err != nil {
		return Entry{}, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	n, err := io.Copy(tmp, io.LimitReader(contextReader{ctx, input}, MaxArchiveBytes+1))
	if err != nil {
		return Entry{}, err
	}
	if n > MaxArchiveBytes {
		return Entry{}, errors.New("архив превышает 100 ГиБ")
	}
	if err = tmp.Close(); err != nil {
		return Entry{}, err
	}
	manifest, err := validateArchive(ctx, tmp.Name())
	if err != nil {
		return Entry{}, err
	}
	var token [16]byte
	if _, err = rand.Read(token[:]); err != nil {
		return Entry{}, err
	}
	id := hex.EncodeToString(token[:])
	final, _ := s.Path(id)
	// Hard-link publication is atomic and never replaces an existing backup.
	if err = os.Link(tmp.Name(), final); err != nil {
		return Entry{}, fmt.Errorf("не удалось сохранить копию: %w", err)
	}
	return Entry{ID: id, ProfileID: manifest.Profile.ID, CreatedAt: manifest.CreatedAt, Size: n}, nil
}

// validateArchive checks the same path rules as Restore and verifies ZIP CRCs and mod hashes.
func validateArchive(ctx context.Context, filename string) (Manifest, error) {
	z, err := zip.OpenReader(filename)
	if err != nil {
		return Manifest{}, errors.New("файл не является корректным ZIP-архивом")
	}
	defer z.Close()
	if len(z.File) > 200000 {
		return Manifest{}, errors.New("в архиве слишком много файлов")
	}
	var manifest Manifest
	found := false
	seen := map[string]bool{}
	available := map[string]bool{}
	var total uint64
	for _, f := range z.File {
		name := f.Name
		if name == "" || strings.Contains(name, `\`) || strings.HasPrefix(name, "/") || path.Clean(name) != name || strings.HasPrefix(name, "../") || !filepath.IsLocal(filepath.FromSlash(name)) || seen[name] {
			return Manifest{}, errors.New("небезопасный путь или повтор файла в архиве")
		}
		seen[name] = true
		if f.FileInfo().Mode()&os.ModeType != 0 {
			return Manifest{}, errors.New("архив содержит неподдерживаемый тип файла")
		}
		if f.UncompressedSize64 > uint64(MaxArchiveBytes)-total {
			return Manifest{}, errors.New("распакованный архив превышает 100 ГиБ")
		}
		total += f.UncompressedSize64
		if name != "manifest.json" && !strings.HasPrefix(name, "data/") && !strings.HasPrefix(name, "mods/") {
			return Manifest{}, errors.New("неизвестный файл в архиве")
		}
		var hash string
		if strings.HasPrefix(name, "mods/") {
			hash = strings.TrimSuffix(strings.TrimPrefix(name, "mods/"), ".jar")
			if name != "mods/"+hash+".jar" || f.UncompressedSize64 > modfiles.MaxBytes {
				return Manifest{}, errors.New("неверный файл мода")
			}
			if _, err = (&modfiles.Files{}).Path(hash); err != nil {
				return Manifest{}, err
			}
		}
		if name == "manifest.json" && f.UncompressedSize64 > 4<<20 {
			return Manifest{}, errors.New("описание копии слишком велико")
		}
		r, err := f.Open()
		if err != nil {
			return Manifest{}, err
		}
		reader := contextReader{ctx, r}
		switch {
		case name == "manifest.json":
			var data []byte
			data, err = io.ReadAll(io.LimitReader(reader, (4<<20)+1))
			if err == nil {
				err = json.Unmarshal(data, &manifest)
			}
			found = true
		case hash != "":
			h := sha256.New()
			_, err = io.Copy(h, reader)
			if err == nil && hex.EncodeToString(h.Sum(nil)) != hash {
				err = errors.New("контрольная сумма мода не совпадает")
			}
			available[hash] = true
		default:
			_, err = io.Copy(io.Discard, reader)
		}
		closeErr := r.Close()
		if err != nil {
			return Manifest{}, fmt.Errorf("повреждён файл %s: %w", name, err)
		}
		if closeErr != nil {
			return Manifest{}, closeErr
		}
	}
	if !found || manifest.Version != 1 || manifest.CreatedAt.IsZero() || len(manifest.Profile.Revisions) == 0 || manifest.Profile.CurrentRevision != len(manifest.Profile.Revisions) {
		return Manifest{}, errors.New("неверное описание резервной копии")
	}
	for _, c := range manifest.Profile.Revisions {
		if _, err = profile.New(manifest.Profile.ID, c); err != nil {
			return Manifest{}, err
		}
		for _, mod := range c.Mods {
			if !available[mod.SHA256] {
				return Manifest{}, fmt.Errorf("файл мода отсутствует: %s", mod.FileName)
			}
		}
	}
	worlds := map[string]bool{}
	for _, w := range manifest.Profile.Worlds {
		if !store.ValidWorldName(w.Name) || worlds[w.Name] || len(w.Seed) > 128 || strings.ContainsAny(w.Seed, "\r\n\x00") {
			return Manifest{}, errors.New("неверный список миров")
		}
		worlds[w.Name] = true
	}
	return manifest, nil
}
