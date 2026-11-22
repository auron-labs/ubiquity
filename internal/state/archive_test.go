package state

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
)

func TestDeleteUnderUsesLiteralCaseSensitivePaths(t *testing.T) {
	for _, dir := range []string{"a_", "a%", "Case", "é_", ""} {
		t.Run(dir, func(t *testing.T) {
			a, err := Open(filepath.Join(t.TempDir(), "archive.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			names := []string{"a_", "a_/f", "ab/f", "a%", "a%/f", "abc/f", "Case/f", "case/f", "é_/f", "éx/f"}
			err = a.Tx(context.Background(), func(tx *sql.Tx) error {
				for _, r := range []int{1, 2} {
					for _, p := range names {
						if err := PutEntry(tx, &Entry{Replica: r, Path: p, Typ: core.File}); err != nil {
							return err
						}
					}
				}
				return DeleteUnder(tx, 1, dir)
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
