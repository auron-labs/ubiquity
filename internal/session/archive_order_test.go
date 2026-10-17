package session

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestReversedRootsPreserveDeletionHistory(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		t.Run(map[bool]string{false: "reverse", true: "legacy-reverse-archive"}[legacy], func(t *testing.T) {
			a, b, st := setup(t)
			writeFile(t, filepath.Join(a, "f"), "base")
			writeFile(t, filepath.Join(a, "keep"), "keep")
			if code, out := runSync(t, b, a, st, nil); code != 0 {
				t.Fatalf("seed %d: %s", code, out)
			}
			if legacy {
				h := sha256.Sum256([]byte(b + "\x00" + a))
				old := filepath.Join(st, "db", "ar"+hex.EncodeToString(h[:8])+".db")
				current := ArchivePath(st, b, a)
				if old != current {
					if err := os.Rename(current, old); err != nil {
						t.Fatal(err)
					}
				}
			}
			os.Remove(filepath.Join(a, "f"))
			if code, out := runSync(t, a, b, st, nil); code != 0 {
				t.Fatalf("reverse sync %d: %s", code, out)
			}
			for _, root := range []string{a, b} {
				if _, err := os.Stat(filepath.Join(root, "f")); !os.IsNotExist(err) {
					t.Errorf("deleted file resurrected in %s", root)
				}
			}
			if code, out := runSync(t, b, a, st, nil); code != 0 {
				t.Fatalf("repeat reversed %d: %s", code, out)
			}
		})
	}
}
