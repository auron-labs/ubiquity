package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// C-REC-20: ignored entries still count as present when deciding whether a
// replica was emptied.
func TestConfirmBigDelCountsIgnoredEntries(t *testing.T) {
	t.Run("root holding only an ignored entry is not emptied", func(t *testing.T) {
		a, b, st := setup(t)
		writeFile(t, filepath.Join(b, "case"), "x")
		if code, out := runSync(t, a, b, st, nil); code != 0 {
			t.Fatalf("initial sync %d: %s", code, out)
		}
		writeFile(t, filepath.Join(a, "dir/child"), "y")
		code, out := runSync(t, a, b, st, map[string]string{"ignore": "Name case"})
		if code != 0 || strings.Contains(out, "emptied") {
			t.Fatalf("exit %d: %s", code, out)
		}
		if got := readFile(t, filepath.Join(b, "dir/child")); got != "y" {
			t.Fatalf("dir/child = %q", got)
		}
	})

	t.Run("requested path holding only an ignored entry is not emptied", func(t *testing.T) {
		a, b, st := setup(t)
		writeFile(t, filepath.Join(a, "d/f"), "x")
		if code, out := runSync(t, a, b, st, nil); code != 0 {
			t.Fatalf("initial sync %d: %s", code, out)
		}
		if err := os.Remove(filepath.Join(a, "d/f")); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(a, "d/ig"), "z")
		code, out := runSync(t, a, b, st, map[string]string{"path": "d", "ignore": "Name ig"})
		if code != 0 || strings.Contains(out, "emptied") {
			t.Fatalf("exit %d: %s", code, out)
		}
		if _, err := os.Stat(filepath.Join(b, "d/f")); !os.IsNotExist(err) {
			t.Fatalf("deletion was not propagated: %v", err)
		}
	})

	t.Run("archived children that are all ignored leave nothing to flag", func(t *testing.T) {
		a, b, st := setup(t)
		writeFile(t, filepath.Join(a, "f"), "x")
		if code, out := runSync(t, a, b, st, nil); code != 0 {
			t.Fatalf("initial sync %d: %s", code, out)
		}
		if err := os.Remove(filepath.Join(a, "f")); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(b, "new"), "y")
		code, out := runSync(t, a, b, st, map[string]string{"ignore": "Name f"})
		if code != 0 || strings.Contains(out, "emptied") {
			t.Fatalf("exit %d: %s", code, out)
		}
		if got := readFile(t, filepath.Join(b, "f")); got != "x" {
			t.Fatalf("ignored file changed: %q", got)
		}
		if got := readFile(t, filepath.Join(a, "new")); got != "y" {
			t.Fatalf("new = %q", got)
		}
	})

	t.Run("an emptied directory still aborts when its other entries are not ignored", func(t *testing.T) {
		a, b, st := setup(t)
		writeFile(t, filepath.Join(a, "f"), "x")
		if code, out := runSync(t, a, b, st, nil); code != 0 {
			t.Fatalf("initial sync %d: %s", code, out)
		}
		if err := os.Remove(filepath.Join(a, "f")); err != nil {
			t.Fatal(err)
		}
		code, out := runSync(t, a, b, st, map[string]string{"ignore": "Name other"})
		if code != 3 || !strings.Contains(out, "completely emptied") {
			t.Fatalf("exit %d: %s", code, out)
		}
		if _, err := os.Stat(filepath.Join(b, "f")); err != nil {
			t.Fatalf("file deleted despite abort: %v", err)
		}
	})

	t.Run("a changed directory whose archived children are all ignored is emptied", func(t *testing.T) {
		a, b, st := setup(t)
		writeFile(t, filepath.Join(a, "d/f"), "x")
		if code, out := runSync(t, a, b, st, nil); code != 0 {
			t.Fatalf("initial sync %d: %s", code, out)
		}
		if err := os.Remove(filepath.Join(a, "d/f")); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(a, "d"), 0o700); err != nil {
			t.Fatal(err)
		}
		code, out := runSync(t, a, b, st, map[string]string{"path": "d", "ignore": "Name f"})
		if code != 3 || !strings.Contains(out, "emptied") {
			t.Fatalf("exit %d: %s", code, out)
		}
	})

	t.Run("a requested file deleted on one side aborts", func(t *testing.T) {
		a, b, st := setup(t)
		writeFile(t, filepath.Join(a, "d/f"), "x")
		writeFile(t, filepath.Join(a, "d/g"), "y")
		if code, out := runSync(t, a, b, st, nil); code != 0 {
			t.Fatalf("initial sync %d: %s", code, out)
		}
		if err := os.Remove(filepath.Join(a, "d/f")); err != nil {
			t.Fatal(err)
		}
		code, out := runSync(t, a, b, st, map[string]string{"path": "d/f"})
		if code != 3 || !strings.Contains(out, "emptied") {
			t.Fatalf("exit %d: %s", code, out)
		}
		if got := readFile(t, filepath.Join(b, "d/f")); got != "x" {
			t.Fatalf("d/f = %q", got)
		}
	})
}
