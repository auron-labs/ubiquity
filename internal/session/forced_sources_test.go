package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestForcedUnchangedSourceUsesActualSnapshot(t *testing.T) {
	for _, change := range []string{"created", "modified", "deleted", "permissions"} {
		t.Run(change, func(t *testing.T) {
			a, b, st := setup(t)
			writeFile(t, filepath.Join(a, "f"), "base")
			if err := os.Chmod(filepath.Join(a, "f"), 0o644); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(a, "keep"), "keep")
			if code, out := runSync(t, a, b, st, nil); code != 0 {
				t.Fatalf("seed %d: %s", code, out)
			}
			switch change {
			case "created":
				writeFile(t, filepath.Join(b, "new"), "remove me")
			case "modified":
				writeFile(t, filepath.Join(b, "f"), "bad change")
			case "deleted":
				os.Remove(filepath.Join(b, "f"))
			case "permissions":
				if err := os.Chmod(filepath.Join(b, "f"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if code, out := runSync(t, a, b, st, map[string]string{"force": a}); code != 0 {
				t.Fatalf("force %d: %s", code, out)
			}
			if got := readFile(t, filepath.Join(b, "f")); got != "base" {
				t.Fatalf("force copied %q", got)
			}
			if _, err := os.Stat(filepath.Join(b, "new")); !os.IsNotExist(err) {
				t.Fatal("forced absent source did not delete newly created file")
			}
			writeFile(t, filepath.Join(a, "f"), "next change")
			if code, out := runSync(t, a, b, st, map[string]string{"fastcheck": "false"}); code != 0 {
				t.Fatalf("archive lost common fingerprint: %d %s", code, out)
			}
			if got := readFile(t, filepath.Join(b, "f")); got != "next change" {
				t.Fatalf("next change not propagated: %q", got)
			}
		})
	}
}
