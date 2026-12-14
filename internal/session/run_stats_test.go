package session

import (
	"database/sql"
	"path/filepath"
	"testing"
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
