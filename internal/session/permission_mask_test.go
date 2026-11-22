package session

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestContentReplacementPreservesUnsyncedPermissionBits(t *testing.T) {
	for _, mask := range []int{0, 0o111} {
		t.Run(strconv.Itoa(mask), func(t *testing.T) {
			a, b, st := setup(t)
			writeFile(t, filepath.Join(a, "f"), "base")
			writeFile(t, filepath.Join(b, "f"), "base")
			if err := os.Chmod(filepath.Join(a, "f"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(filepath.Join(b, "f"), 0o640); err != nil {
				t.Fatal(err)
			}
			ov := map[string]string{"perms": strconv.Itoa(mask)}
			if code, out := runSync(t, a, b, st, ov); code != 0 {
				t.Fatalf("seed %d: %s", code, out)
			}
			writeFile(t, filepath.Join(a, "f"), "changed content")
			if err := os.Chmod(filepath.Join(a, "f"), 0o744); err != nil {
				t.Fatal(err)
			}
			if code, out := runSync(t, a, b, st, ov); code != 0 {
				t.Fatalf("update %d: %s", code, out)
			}
			info, err := os.Stat(filepath.Join(b, "f"))
			if err != nil {
				t.Fatal(err)
			}
			want := os.FileMode(0o640)
			if mask != 0 {
				want = 0o740
			}
			if info.Mode().Perm() != want {
				t.Fatalf("mode %o, want %o", info.Mode().Perm(), want)
			}
		})
	}
}
