package session

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
)

func TestDirectoryDeletionConflictsWithDescendantChanges(t *testing.T) {
	for _, change := range []string{"edit", "create"} {
		for _, reverse := range []bool{false, true} {
			t.Run(change+map[bool]string{false: "/a-to-b", true: "/b-to-a"}[reverse], func(t *testing.T) {
				a, b, st := setup(t)
				writeFile(t, filepath.Join(a, "d/f"), "base")
				writeFile(t, filepath.Join(a, "keep"), "keep")
				if code, out := runSync(t, a, b, st, nil); code != 0 {
					t.Fatalf("seed: %d %s", code, out)
				}
				doomed, changed := a, b
				if reverse {
					doomed, changed = b, a
				}
				if err := os.RemoveAll(filepath.Join(doomed, "d")); err != nil {
					t.Fatal(err)
				}
				name := "d/f"
				if change == "create" {
					name = "d/new"
				}
				writeFile(t, filepath.Join(changed, name), "independent change")
				code, out := runSync(t, a, b, st, nil)
				if code != core.ExitSkippy {
					t.Fatalf("want conflict, got %d: %s", code, out)
				}
				if got := readFile(t, filepath.Join(changed, name)); got != "independent change" {
					t.Fatalf("changed child lost: %q", got)
				}
			})
		}
	}
}

func TestAtomicDirectoryConflictsOnIndependentChildEdits(t *testing.T) {
	a, b, st := setup(t)
	writeFile(t, filepath.Join(a, "d/f"), "base")
	writeFile(t, filepath.Join(a, "d/g"), "base")
	ov := map[string]string{"atomic": "Path d"}
	if code, out := runSync(t, a, b, st, ov); code != 0 {
		t.Fatalf("seed: %d %s", code, out)
	}
	writeFile(t, filepath.Join(a, "d/f"), "a edit")
	writeFile(t, filepath.Join(b, "d/g"), "b edit")
	code, out := runSync(t, a, b, st, ov)
	if code != core.ExitSkippy {
		t.Fatalf("want atomic conflict, got %d: %s", code, out)
	}
	if readFile(t, filepath.Join(b, "d/f")) != "base" || readFile(t, filepath.Join(a, "d/g")) != "base" {
		t.Fatal("atomic directory was partially merged")
	}
}
