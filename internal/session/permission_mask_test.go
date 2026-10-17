package session

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestContentReplacementPreservesUnsyncedPermissionBits(t *testing.T) {
	for _, mask := range []int{0, 0111} {
		t.Run(fmt.Sprint(mask), func(t *testing.T) {
			a, b, st := setup(t)
			writeFile(t, filepath.Join(a, "f"), "base")
			writeFile(t, filepath.Join(b, "f"), "base")
			os.Chmod(filepath.Join(a, "f"), 0644)
			os.Chmod(filepath.Join(b, "f"), 0640)
			ov := map[string]string{"perms": fmt.Sprint(mask)}
			if code, out := runSync(t, a, b, st, ov); code != 0 {
				t.Fatalf("seed %d: %s", code, out)
			}
			writeFile(t, filepath.Join(a, "f"), "changed content")
			os.Chmod(filepath.Join(a, "f"), 0744)
			if code, out := runSync(t, a, b, st, ov); code != 0 {
				t.Fatalf("update %d: %s", code, out)
			}
			info, err := os.Stat(filepath.Join(b, "f"))
			if err != nil {
				t.Fatal(err)
			}
			want := os.FileMode(0640)
			if mask != 0 {
				want = 0740
			}
			if info.Mode().Perm() != want {
				t.Fatalf("mode %o, want %o", info.Mode().Perm(), want)
			}
		})
	}
}
