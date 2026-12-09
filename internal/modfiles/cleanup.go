package modfiles

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DraftGrace protects recently uploaded, not-yet-saved files from cleanup.
const DraftGrace = 24 * time.Hour

type Candidate struct {
	Hash string `json:"hash"`
	Size int64  `json:"size"`
}

func (f *Files) Candidates(refs map[string]struct{}, now time.Time) ([]Candidate, error) {
	entries, err := os.ReadDir(f.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return []Candidate{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Candidate{}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".jar") {
			continue
		}
		hash := strings.TrimSuffix(name, ".jar")
		if !hashPattern.MatchString(hash) {
			continue
		}
		if _, ok := refs[hash]; ok {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || !info.ModTime().Before(now.Add(-DraftGrace)) {
			continue
		}
		out = append(out, Candidate{Hash: hash, Size: info.Size()})
	}
	return out, nil
}

// RemoveCandidates is called under the server's cleanup lock after references are rechecked.
func (f *Files) RemoveCandidates(candidates []Candidate) (int, int64, error) {
	var count int
	var size int64
	for _, c := range candidates {
		path, err := f.Path(c.Hash)
		if err != nil {
			return count, size, err
		}
		if err = os.Remove(filepath.Clean(path)); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return count, size, err
		}
		count++
		size += c.Size
	}
	return count, size, nil
}
