package session

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/prefs"
)

func TestLoadRejectsPathsOutsideRoots(t *testing.T) {
	a, b, st := setup(t)
	for _, p := range []string{"../outside", "d/../../outside", "d/../f", "/absolute", "bad\x00name"} {
		t.Run(p, func(t *testing.T) {
			_, err := Load(context.Background(), st, []string{a, b}, prefs.CliOverrides{"path": {p}, "force": {a}})
			if err == nil {
				t.Fatalf("accepted unsafe path %q", p)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(st, "db")); !os.IsNotExist(err) {
		t.Fatalf("invalid paths created archive state: %v", err)
	}
}
