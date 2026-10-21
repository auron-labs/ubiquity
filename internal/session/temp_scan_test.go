package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInterruptedTransferTempsNeverSynchronize(t *testing.T) {
	a, b, st := setup(t)
	names := []string{".unison.partial.hash.unison.tmp", ".unison.directory.hash.random.unison.tmp"}
	writeFile(t, filepath.Join(a, names[0]), "incomplete bytes")
	writeFile(t, filepath.Join(a, names[1], "child"), "incomplete tree")
	writeFile(t, filepath.Join(a, "keep"), "keep")
	if code, out := runSync(t, a, b, st, nil); code != 0 {
		t.Fatalf("sync %d: %s", code, out)
	}
	for _, name := range names {
		if _, err := os.Lstat(filepath.Join(b, name)); !os.IsNotExist(err) {
			t.Fatalf("temporary object synchronized: %s", name)
		}
	}
	if readFile(t, filepath.Join(b, "keep")) != "keep" {
		t.Fatal("ordinary file was ignored")
	}
}
