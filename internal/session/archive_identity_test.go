package session

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/replica"
)

func TestArchiveHostIdentityAndAliases(t *testing.T) {
	for _, alias := range []bool{false, true} {
		t.Run(map[bool]string{false: "new-host", true: "aliased-host"}[alias], func(t *testing.T) {
			a, b, st := setup(t)
			writeFile(t, filepath.Join(a, "f"), "base")
			writeFile(t, filepath.Join(a, "keep"), "keep")
			run := func(ov prefs.CliOverrides) {
				t.Helper()
				ov["batch"] = []string{"true"}
				s, err := Load(context.Background(), st, []string{a, b}, ov)
				if err != nil {
					t.Fatal(err)
				}
				var out bytes.Buffer
				if code := Run(context.Background(), s, &out, &out); code != 0 {
					t.Fatalf("sync=%d %s", code, out.String())
				}
			}
			run(prefs.CliOverrides{"clienthostname": {"old-host"}})
			if err := os.Remove(filepath.Join(a, "f")); err != nil {
				t.Fatal(err)
			}
			ov := prefs.CliOverrides{"clienthostname": {"new-host"}}
			if alias {
				for _, path := range []string{a, b} {
					ov["rootalias"] = append(ov["rootalias"], replica.ArchiveRootName("new-host", path)+" -> "+replica.ArchiveRootName("old-host", path))
				}
			}
			run(ov)
			for _, root := range []string{a, b} {
				_, err := os.Stat(filepath.Join(root, "f"))
				if alias && !os.IsNotExist(err) || !alias && err != nil {
					t.Errorf("f after host change (alias=%v): %v", alias, err)
				}
			}
		})
	}
}
