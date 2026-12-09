// Package modfiles stores immutable mod archives by content hash.
package modfiles

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const MaxBytes = 256 << 20

var hashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

type Files struct{ Dir string }

func (f *Files) Path(hash string) (string, error) {
	if !hashPattern.MatchString(hash) {
		return "", errors.New("неверная контрольная сумма")
	}
	return filepath.Join(f.Dir, hash+".jar"), nil
}
func (f *Files) Put(r io.Reader) (string, error) {
	if err := os.MkdirAll(f.Dir, 0700); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(f.Dir, "upload-*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(r, MaxBytes+1))
	if err != nil {
		tmp.Close()
		return "", err
	}
	if n > MaxBytes {
		tmp.Close()
		return "", errors.New("файл превышает 256 МиБ")
	}
	if err = tmp.Chmod(0644); err != nil {
		tmp.Close()
		return "", err
	}
	if err = tmp.Close(); err != nil {
		return "", err
	}
	z, err := zip.OpenReader(tmp.Name())
	if err != nil {
		return "", errors.New("файл не является корректным JAR-архивом")
	}
	z.Close()
	hash := hex.EncodeToString(h.Sum(nil))
	path, _ := f.Path(hash)
	if _, err = os.Stat(path); err == nil {
		// Renew the draft protection when an existing archive is uploaded again.
		if err = os.Chtimes(path, time.Now(), time.Now()); err != nil {
			return "", err
		}
		return hash, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		if _, statErr := os.Stat(path); statErr != nil {
			return "", err
		}
	}
	return hash, nil
}
func (f *Files) Verify(hash string) (string, error) {
	path, err := f.Path(hash)
	if err != nil {
		return "", err
	}
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("файл мода %s недоступен: %w", hash, err)
	}
	defer file.Close()
	h := sha256.New()
	if _, err = io.Copy(h, file); err != nil {
		return "", err
	}
	if hex.EncodeToString(h.Sum(nil)) != hash {
		return "", errors.New("контрольная сумма файла мода не совпадает")
	}
	return filepath.Abs(path)
}
