package state

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
)

func writeMeta(a *Archive, k, v string) error {
	return a.Tx(context.Background(), func(tx *sql.Tx) error { return setMeta(tx, k, v) })
}

func TestArchivePathWithURISyntax(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state?x=1#frag %20")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "archive.db")
	a, err := Open(path, false)
	if err != nil {
		t.Fatal(err)
	}
	err = a.BindRoots("one", "two")
	a.Close()
	if err != nil {
		t.Fatal(err)
	}
	if r1, r2, err := ReadRoots(path); err != nil || r1 != "one" || r2 != "two" {
		t.Fatalf("roots %q %q: %v", r1, r2, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("archive not created at its path: %v", err)
	}
}

func TestDeleteUnderUsesLiteralCaseSensitivePaths(t *testing.T) {
	for _, dir := range []string{"a_", "a%", "Case", "é_", ""} {
		t.Run(dir, func(t *testing.T) {
			a, err := Open(filepath.Join(t.TempDir(), "archive.db"), false)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			names := []string{"a_", "a_/f", "ab/f", "a%", "a%/f", "abc/f", "Case/f", "case/f", "é_/f", "éx/f"}
			err = a.Tx(context.Background(), func(tx *sql.Tx) error {
				for _, r := range []int{1, 2} {
					for _, p := range names {
						if err := putEntry(tx, &Entry{Replica: r, Path: p, Typ: core.File}); err != nil {
							return err
						}
					}
				}
				return deleteUnder(tx, 1, dir)
			})
			if err != nil {
				t.Fatal(err)
			}
			got, err := a.Load(1)
			if err != nil {
				t.Fatal(err)
			}
			other, err := a.Load(2)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range names {
				_, present := got[p]
				if present == core.Under(p, dir) {
					t.Errorf("path %q present=%v after deleting %q", p, present, dir)
				}
			}
			if len(other) != len(names) {
				t.Fatal("other replica archive changed")
			}
		})
	}
}
