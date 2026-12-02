package parity

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/state"
)

// Normalize the engines' own audit formats without requiring a shared archive.
func captureMoveAudit(t *testing.T, want *int, stateDir string, reference bool) func() {
	t.Helper()
	if want == nil {
		return func() {}
	}
	if reference {
		read := func() int {
			data, err := os.ReadFile(filepath.Join(stateDir, "move-audit.log"))
			if os.IsNotExist(err) {
				return 0
			}
			must(t, err)
			return strings.Count(string(data), "[END] Moving/renaming file ")
		}
		before := read()
		return func() {
			if got := read() - before; got != *want {
				t.Errorf("ref completed move count=%d want=%d", got, *want)
			}
		}
	}
	read := func(after int64) (int64, int) {
		files, err := filepath.Glob(filepath.Join(stateDir, "db", "ar*.db"))
		must(t, err)
		if len(files) == 0 {
			return 0, 0
		}
		if len(files) != 1 {
			t.Fatalf("expected one operation archive, got %v", files)
		}
		last, _, moved, err := state.AuditOps(files[0], after)
		must(t, err)
		return last, moved
	}
	before, _ := read(0)
	return func() {
		if _, got := read(before); got != *want {
			t.Errorf("go completed move count=%d want=%d", got, *want)
		}
	}
}
