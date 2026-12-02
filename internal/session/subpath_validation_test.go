package session

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/prefs"
)

func TestLoadRejectsPathsOutsideRoots(t *testing.T) {
	a, b, st := setup(t)
	for _, p := range []string{"../outside", "d/../../outside", "d/../f", "/absolute", "bad\x00name"} {
		t.Run(p, func(t *testing.T) {
			_, err := Load(context.Background(), st, []string{a, b}, prefs.CliOverrides{"path": {p}})
			if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("path %q", p)) {
				t.Fatalf("unsafe path %q: error %v", p, err)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(st, "db")); !os.IsNotExist(err) {
		t.Fatalf("invalid paths created archive state: %v", err)
	}
}
