package session

import (
	"github.com/aaronflorey/unison-rs/internal/core"
	"os"
	"path/filepath"
	"testing"
)

func TestUnreadableRootPreservesReplicaAndArchive(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission failure requires an unprivileged user")
	}
	for _, guard := range []string{"true", "false"} {
		t.Run(guard, func(t *testing.T) {
			a, b, st := setup(t)
			writeFile(t, filepath.Join(a, "f"), "valuable")
			if code, out := runSync(t, a, b, st, nil); code != 0 {
				t.Fatalf("seed %d: %s", code, out)
			}
			if err := os.Chmod(a, 0); err != nil {
				t.Fatal(err)
			}
			defer os.Chmod(a, 0700)
			code, out := runSync(t, a, b, st, map[string]string{"confirmbigdel": guard})
			if code != core.ExitSkippy {
				t.Errorf("want scan problem, got %d: %s", code, out)
			}
			if got := readFile(t, filepath.Join(b, "f")); got != "valuable" {
				t.Fatalf("destination changed: %q", got)
			}
			os.Chmod(a, 0700)
			if code, out := runSync(t, a, b, st, nil); code != 0 {
				t.Fatalf("recovery %d: %s", code, out)
			}
		})
	}
}
