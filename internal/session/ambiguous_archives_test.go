package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDuplicateOrderedArchivesFailBeforeChangingFiles(t *testing.T) {
	a, b, st := setup(t)
	writeFile(t, filepath.Join(a, "f"), "base")
	if code, out := runSync(t, a, b, st, nil); code != 0 {
		t.Fatal(code, out)
	}
	first, second := orderedArchivePath(st, a, b), orderedArchivePath(st, b, a)
	data, err := os.ReadFile(archivePath(t, st, a, b))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(first, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, data, 0o600); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(a, "f"), "new change")
	if code, out := runSync(t, a, b, st, nil); code != 3 {
		t.Fatalf("ambiguous history selected silently: %d %s", code, out)
	}
	if readFile(t, filepath.Join(b, "f")) != "base" {
		t.Fatal("files changed before archive ambiguity resolved")
	}
	for _, p := range []string{first, second} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("archive discarded: %s %v", p, err)
		}
	}
}
