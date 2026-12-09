package modfiles

import (
	"archive/zip"
	"bytes"
	"os"
	"testing"
)

func TestPutVerifyAndDetectCorruption(t *testing.T) {
	var archive bytes.Buffer
	w := zip.NewWriter(&archive)
	f, err := w.Create("META-INF/mods.toml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write([]byte("mod")); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	files := Files{Dir: t.TempDir()}
	hash, err := files.Put(bytes.NewReader(archive.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	path, err := files.Verify(hash)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = files.Verify(hash); err == nil {
		t.Fatal("corruption accepted")
	}
	if _, err = files.Put(bytes.NewReader([]byte("not a jar"))); err == nil {
		t.Fatal("invalid archive accepted")
	}
	if _, err = files.Path("../bad"); err == nil {
		t.Fatal("invalid hash accepted")
	}
}
