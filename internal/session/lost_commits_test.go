package session

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
)

// Power loss can drop a run's newest commits while its disk changes survive
// (C-PROP-4). Restoring the archive from before the run reproduces that.
func TestLostCommits(t *testing.T) {
	const absent = "\x00"
	write := func(root, name, data string) func(*testing.T) {
		return func(t *testing.T) { writeFile(t, filepath.Join(root, name), data) }
	}
	remove := func(root, name string) func(*testing.T) {
		return func(t *testing.T) {
			if err := os.Remove(filepath.Join(root, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	rename := func(root, from, to string) func(*testing.T) {
		return func(t *testing.T) {
			if err := os.Rename(filepath.Join(root, from), filepath.Join(root, to)); err != nil {
				t.Fatal(err)
			}
		}
	}
	chmod := func(root, name string, mode os.FileMode) func(*testing.T) {
		return func(t *testing.T) {
			if err := os.Chmod(filepath.Join(root, name), mode); err != nil {
				t.Fatal(err)
			}
		}
	}
	base := t.TempDir()
	a, b := filepath.Join(base, "a"), filepath.Join(base, "b")
	type tree map[string]string
	for _, tc := range []struct {
		name string
		// change is propagated from a to b by the run whose commits are lost;
		// after is what the user does on b before the next run.
		change, after func(*testing.T)
		moves         bool
		exit          int
		a, b          tree
	}{
		{name: "copy", change: write(a, "g", "new"), a: tree{"g": "new"}, b: tree{"g": "new"}},
		{
			name: "copy then edit", change: write(a, "g", "new"), after: write(b, "g", "edit"),
			exit: core.ExitSkippy, a: tree{"g": "new"}, b: tree{"g": "edit"},
		},
		{
			name: "copy then delete resurrects", change: write(a, "g", "new"), after: remove(b, "g"),
			a: tree{"g": "new"}, b: tree{"g": "new"},
		},

		{name: "update", change: write(a, "f", "v2"), a: tree{"f": "v2"}, b: tree{"f": "v2"}},
		{
			name: "update then edit", change: write(a, "f", "v2"), after: write(b, "f", "v3"),
			exit: core.ExitSkippy, a: tree{"f": "v2"}, b: tree{"f": "v3"},
		},
		{
			name: "update then delete", change: write(a, "f", "v2"), after: remove(b, "f"),
			exit: core.ExitSkippy, a: tree{"f": "v2"}, b: tree{"f": absent},
		},
		// The stale row makes the reverted side look unchanged.
		{
			name: "update then revert is overwritten", change: write(a, "f", "v2"), after: write(b, "f", "v1"),
			a: tree{"f": "v2"}, b: tree{"f": "v2"},
		},

		{name: "delete", change: remove(a, "f"), a: tree{"f": absent}, b: tree{"f": absent}},
		{
			name: "delete then recreate", change: remove(a, "f"), after: write(b, "f", "v2"),
			exit: core.ExitSkippy, a: tree{"f": absent}, b: tree{"f": "v2"},
		},
		{
			name: "delete then restore is deleted again", change: remove(a, "f"), after: write(b, "f", "v1"),
			a: tree{"f": absent}, b: tree{"f": absent},
		},

		{name: "properties", change: chmod(a, "f", 0o600), a: tree{"f": "v1"}, b: tree{"f": "v1"}},
		{
			name: "properties then edit", change: chmod(a, "f", 0o600), after: write(b, "f", "v2"),
			exit: core.ExitSkippy, a: tree{"f": "v1"}, b: tree{"f": "v2"},
		},
		{
			name: "properties then revert is overwritten", change: chmod(a, "f", 0o600), after: chmod(b, "f", 0o644),
			a: tree{"f": "v1"}, b: tree{"f": "v1"},
		},

		{
			name: "move", change: rename(a, "f", "g"), moves: true,
			a: tree{"f": absent, "g": "v1"}, b: tree{"f": absent, "g": "v1"},
		},
		{
			name: "move then edit", change: rename(a, "f", "g"), moves: true, after: write(b, "g", "v2"),
			exit: core.ExitSkippy, a: tree{"f": absent, "g": "v1"}, b: tree{"f": absent, "g": "v2"},
		},
		{
			name: "move then move back is moved again", change: rename(a, "f", "g"), moves: true, after: rename(b, "g", "f"),
			a: tree{"f": absent, "g": "v1"}, b: tree{"f": absent, "g": "v1"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, dir := range []string{a, b} {
				if err := os.RemoveAll(dir); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			st := t.TempDir()
			options := map[string]string{}
			if tc.moves {
				options["movesexperimental"] = "true"
			}
			sync := func(want int) {
				t.Helper()
				if code, out := runSync(t, a, b, st, options); code != want {
					t.Fatalf("exit %d, want %d\n%s", code, want, out)
				}
			}
			writeFile(t, filepath.Join(a, "f"), "v1")
			writeFile(t, filepath.Join(a, "other"), "other")
			sync(core.ExitPerfect)
			archive := archivePath(t, st, a, b)
			before, err := os.ReadFile(archive)
			if err != nil {
				t.Fatal(err)
			}
			tc.change(t)
			sync(core.ExitPerfect)
			if _, err := os.Stat(archive + "-wal"); !os.IsNotExist(err) {
				t.Fatalf("a closed archive left a WAL: %v", err)
			}
			if err := os.WriteFile(archive, before, 0o644); err != nil {
				t.Fatal(err)
			}
			if tc.after != nil {
				tc.after(t)
			}
			sync(tc.exit)
			check := func(root string, want tree) {
				t.Helper()
				for name, data := range want {
					got, err := os.ReadFile(filepath.Join(root, name))
					if os.IsNotExist(err) {
						got, err = []byte(absent), nil
					}
					if err != nil {
						t.Fatal(err)
					}
					if string(got) != data {
						t.Errorf("%s/%s = %q, want %q", filepath.Base(root), name, got, data)
					}
				}
			}
			check(a, tc.a)
			check(b, tc.b)
			if tc.exit == core.ExitPerfect {
				for _, name := range []string{"f", "g"} {
					ia, errA := os.Stat(filepath.Join(a, name))
					ib, errB := os.Stat(filepath.Join(b, name))
					if (errA == nil) != (errB == nil) || errA == nil && ia.Mode() != ib.Mode() {
						t.Errorf("%s differs: %v %v", name, ia, ib)
					}
				}
			}
		})
	}
}
