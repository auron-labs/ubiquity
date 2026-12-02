package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
)

// copyonconflict keeps the destination whenever the chosen direction is not
// the default (transport.ml notDefault), not only when resolving a conflict.
// An absent destination receives the propagated object under the
// "_was_deleted" name (files.ml finishCopy); setProp never copies.
func TestCopyOnConflictWhenDirectionOverridden(t *testing.T) {
	date := time.Now().Format("2006-01-02")
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, a string)
		want   map[string]string
	}{
		{
			"modified", func(t *testing.T, a string) { writeFile(t, filepath.Join(a, "f"), "two") },
			map[string]string{"f": "one", "f (conflict_on_" + date + ")": "two"},
		},
		{"deleted", func(t *testing.T, a string) {
			if err := os.Remove(filepath.Join(a, "f")); err != nil {
				t.Fatal(err)
			}
		}, map[string]string{"f (conflict_on_" + date + "_was_deleted)": "one"}},
		{"props", func(t *testing.T, a string) {
			if err := os.Chmod(filepath.Join(a, "f"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, map[string]string{"f": "one"}},
		{"symlink", func(t *testing.T, a string) {
			if err := os.Remove(filepath.Join(a, "l")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("changed", filepath.Join(a, "l")); err != nil {
				t.Fatal(err)
			}
		}, map[string]string{"f": "one", "l (conflict_on_" + date + ")": "-> changed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b, st := setup(t)
			writeFile(t, filepath.Join(a, "f"), "one")
			writeFile(t, filepath.Join(a, "keep"), "k")
			if err := os.Symlink("target", filepath.Join(a, "l")); err != nil {
				t.Fatal(err)
			}
			if code, out := runSync(t, a, b, st, nil); code != core.ExitPerfect {
				t.Fatal(code, out)
			}
			tc.change(t, a)
			if code, out := runSync(t, a, b, st, map[string]string{"force": b, "copyonconflict": "true"}); code != core.ExitPerfect {
				t.Fatal(code, out)
			}
			got := map[string]string{}
			entries, err := os.ReadDir(a)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				p := filepath.Join(a, entry.Name())
				if target, err := os.Readlink(p); err == nil {
					got[entry.Name()] = "-> " + target
				} else {
					got[entry.Name()] = readFile(t, p)
				}
			}
			tc.want["keep"], tc.want["l"] = "k", "-> target"
			if len(got) != len(tc.want) {
				t.Fatalf("replica a = %v, want %v", got, tc.want)
			}
			for name, data := range tc.want {
				if got[name] != data {
					t.Fatalf("replica a = %v, want %v", got, tc.want)
				}
			}
		})
	}
}
