package modfiles

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCandidatesProtectReferencesRecentAndUnrecognizedFiles(t *testing.T) {
	dir := t.TempDir()
	f := Files{Dir: dir}
	old := time.Now().Add(-48 * time.Hour)
	write := func(name string, age time.Time) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("jar"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, age, age); err != nil {
			t.Fatal(err)
		}
	}
	used := strings.Repeat("a", 64)
	unused := strings.Repeat("b", 64)
	recent := strings.Repeat("c", 64)
	write(used+".jar", old)
	write(unused+".jar", old)
	write(recent+".jar", time.Now())
	write("unrelated.jar", old)
	list, err := f.Candidates(map[string]struct{}{used: {}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Hash != unused {
		t.Fatalf("unexpected candidates: %+v", list)
	}
	count, size, err := f.RemoveCandidates(list)
	if err != nil || count != 1 || size != 3 {
		t.Fatalf("%d %d %v", count, size, err)
	}
	for _, name := range []string{used + ".jar", recent + ".jar", "unrelated.jar"} {
		if _, err = os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("lost %s: %v", name, err)
		}
	}
}
