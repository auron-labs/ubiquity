package session

import (
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
)

// A completed run records its statistics and each operation in the archive.
func TestRunRecordsStatistics(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "stat.txt"), "data")
	if code, out := runSync(t, ra, rb, st, nil); code != 0 {
		t.Fatalf("sync exit %d: %s", code, out)
	}
	db, err := sql.Open("sqlite", archivePath(t, st, ra, rb))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var action, dir, status string
	var bytes int64
	if err := db.QueryRow(
		`SELECT action, direction, bytes, status FROM ops WHERE path='stat.txt' LIMIT 1`,
	).Scan(&action, &dir, &bytes, &status); err != nil {
		t.Fatalf("ops row for stat.txt: %v", err)
	}
	if action != "copy" || dir != "---->" || status != "ok" || bytes != 4 {
		t.Fatalf("unexpected ops row: action=%q dir=%q bytes=%d status=%q", action, dir, bytes, status)
	}
	var exitCode, files int
	if err := db.QueryRow(`SELECT exit_code, files FROM runs ORDER BY id DESC LIMIT 1`).Scan(&exitCode, &files); err != nil {
		t.Fatalf("runs row: %v", err)
	}
	if exitCode != 0 {
		t.Fatalf("last run exit_code=%d, want 0", exitCode)
	}
}

// A run with nothing to propagate still records its statistics.
func TestNoOpRunRecordsStatistics(t *testing.T) {
	ra, rb, st := setup(t)
	for i := range 2 {
		if code, out := runSync(t, ra, rb, st, nil); code != 0 {
			t.Fatalf("sync %d exit %d: %s", i, code, out)
		}
	}
	db, err := sql.Open("sqlite", archivePath(t, st, ra, rb))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var runs int
	if err := db.QueryRow(`SELECT count(*) FROM runs`).Scan(&runs); err != nil {
		t.Fatal(err)
	}
	if runs != 2 {
		t.Fatalf("runs rows = %d, want 2", runs)
	}
}

// Items that succeed log with their archive rows and the rest log on their
// own; either way each item has exactly one ops row.
func TestEachItemHasOneOpsRow(t *testing.T) {
	ra, rb, st := setup(t)
	for _, name := range []string{"conflict", "deleted", "props"} {
		writeFile(t, filepath.Join(ra, name), "v1")
	}
	if code, out := runSync(t, ra, rb, st, nil); code != 0 {
		t.Fatalf("seed exit %d: %s", code, out)
	}
	writeFile(t, filepath.Join(ra, "conflict"), "left")
	writeFile(t, filepath.Join(rb, "conflict"), "right")
	writeFile(t, filepath.Join(ra, "dir", "child"), "new")
	writeFile(t, filepath.Join(ra, "file"), "new")
	if err := os.Remove(filepath.Join(ra, "deleted")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(ra, "props"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := runSync(t, ra, rb, st, nil); code != core.ExitSkippy {
		t.Fatalf("sync exit %d: %s", code, out)
	}
	db, err := sql.Open("sqlite", archivePath(t, st, ra, rb))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT action || ' ' || path || ' ' || status FROM ops WHERE id > 3 ORDER BY path`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var row string
		if err := rows.Scan(&row); err != nil {
			t.Fatal(err)
		}
		got = append(got, row)
	}
	want := []string{"conflict conflict skip", "delete deleted ok", "copy dir ok", "copy file ok", "setprops props ok"}
	if err := rows.Err(); err != nil || !slices.Equal(got, want) {
		t.Fatalf("ops rows %q, want %q (%v)", got, want, err)
	}
}
