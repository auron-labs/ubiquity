package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestArchiveSymlinkUsesSameWAL(t *testing.T) {
	dir := t.TempDir()
	realPath, alias := filepath.Join(dir, "original.db"), filepath.Join(dir, "identity.db")
	a, err := Open(realPath, false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := os.Symlink(filepath.Base(realPath), alias); err != nil {
		t.Fatal(err)
	}
	b, err := Open(alias, false)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err := writeMeta(a, "symlink-test", "first"); err != nil {
		t.Fatal(err)
	}
	if value, err := b.meta("symlink-test"); err != nil || value != "first" {
		t.Fatalf("alias read=%q %v", value, err)
	}
	if err := writeMeta(b, "symlink-test", "second"); err != nil {
		t.Fatal(err)
	}
	if value, err := a.meta("symlink-test"); err != nil || value != "second" {
		t.Fatalf("original read=%q %v", value, err)
	}
	if _, err := os.Stat(realPath + "-wal"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(alias + "-wal"); !os.IsNotExist(err) {
		t.Fatalf("independent alias WAL: %v", err)
	}
}
