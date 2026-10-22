package parity

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

// Normalize the engines' own audit formats without requiring a shared archive.
func captureMoveAudit(t *testing.T, want *int, state string, reference bool) func() {
	t.Helper()
	if want == nil {
		return func() {}
	}
	if reference {
		read := func() int {
			data, err := os.ReadFile(filepath.Join(state, "move-audit.log"))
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
		files, err := filepath.Glob(filepath.Join(state, "db", "ar*.db"))
		must(t, err)
		if len(files) == 0 {
			return 0, 0
		}
		if len(files) != 1 {
			t.Fatalf("expected one operation archive, got %v", files)
		}
		u := url.URL{Scheme: "file", Path: files[0], RawQuery: "mode=ro"}
		db, err := sql.Open("sqlite", u.String())
		must(t, err)
		defer db.Close()
		var last int64
		var moved int
		must(t, db.QueryRow("SELECT coalesce(max(id),0) FROM ops").Scan(&last))
		must(t, db.QueryRow("SELECT count(*) FROM ops WHERE id > ? AND action='move' AND status='ok'", after).Scan(&moved))
		return last, moved
	}
	before, _ := read(0)
	return func() {
		if _, got := read(before); got != *want {
			t.Errorf("go completed move count=%d want=%d", got, *want)
		}
	}
}
