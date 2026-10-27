package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBackupFailurePreventsOverwrite(t *testing.T) {
	a, b, state := setup(t)
	writeFile(t, filepath.Join(a, "f"), "original")
	if code, out := runSync(t, a, b, state, nil); code != 0 {
		t.Fatal(code, out)
	}
	writeFile(t, filepath.Join(a, "f"), "replacement")
	writeFile(t, filepath.Join(state, "blocked"), "not a directory")
	for _, name := range []string{"UNISONBACKUPDIR", "UNISONMIRRORDIR"} {
		t.Setenv(name, "") // restore the original environment after this test
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	code, out := runSync(t, a, b, state, map[string]string{"backup": "Name *", "backupdir": filepath.Join(state, "blocked/backup")})
	if code != 2 {
		t.Fatalf("wanted failure, got %d: %s", code, out)
	}
	if got := readFile(t, filepath.Join(b, "f")); got != "original" {
		t.Fatalf("destination overwritten despite failed backup: %q", got)
	}
	if code, out := runSync(t, a, b, state, map[string]string{"backup": "Name *", "backupdir": filepath.Join(state, "backup")}); code != 0 {
		t.Fatal(code, out)
	}
	if got := readFile(t, filepath.Join(state, "backup/f")); got != "original" {
		t.Fatalf("retry lost old version: %q", got)
	}
}

func TestBackupCurrentDoesNotStashUnresolvedConflict(t *testing.T) {
	a, b, state := setup(t)
	writeFile(t, filepath.Join(a, "f"), "one")
	writeFile(t, filepath.Join(b, "f"), "two")
	code, out := runSync(t, a, b, state, map[string]string{"backupcurr": "Name *", "backuploc": "local"})
	if code != 1 {
		t.Fatal(code, out)
	}
	for _, root := range []string{a, b} {
		if _, err := os.Stat(filepath.Join(root, ".bak.0.f")); !os.IsNotExist(err) {
			t.Fatalf("unresolved content was stashed: %v", err)
		}
	}
}
