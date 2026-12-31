package session

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/replica"
)

// killedRun propagates a's changes to b and stops before the run's flush, as
// SIGKILL would.
func killedRun(t *testing.T, a, b, st string, options map[string]string) {
	t.Helper()
	run, items := prepareRun(t, a, b, st, options)
	if len(items) == 0 {
		t.Fatal("nothing to propagate")
	}
	for _, it := range items {
		if res := run.propagateItem(context.Background(), it); !res.OK {
			t.Fatalf("%s: %+v", it.Path, res)
		}
	}
	if err := run.arch.Close(); err != nil {
		t.Fatal(err)
	}
}

// restartHost makes the archive's rows look written before the last boot.
func restartHost(t *testing.T, a, b, st string) {
	t.Helper()
	db, err := sql.Open("sqlite", archivePath(t, st, a, b))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	res, err := db.Exec(`UPDATE meta SET value='earlier boot' WHERE key='unflushedBoot'`)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		t.Fatalf("no boot recorded: %d %v", n, err)
	}
}

func unflushed(t *testing.T, a, b, st string) (n int) {
	t.Helper()
	db, err := sql.Open("sqlite", archivePath(t, st, a, b))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.QueryRow(`SELECT COUNT(*) FROM unflushed`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A restart can lose copied data whose archive rows survived. The damaged
// copy must not propagate back over the original.
func TestRestartBeforeFlushKeepsOriginals(t *testing.T) {
	const absent = "\x00"
	for _, tc := range []struct {
		name    string
		change  func(t *testing.T, a string)
		damaged string // path on b, with what the restart left there
		left    string
		moves   bool
		swap    bool // the next run names the roots in the other order
		exit    int
		a, b    string // the damaged path afterwards
	}{
		{name: "empty copy", damaged: "new", left: "", exit: core.ExitSkippy, a: "new", b: ""},
		{name: "empty copy, roots swapped", damaged: "new", left: "", swap: true, exit: core.ExitSkippy, a: "new", b: ""},
		{name: "missing copy", damaged: "new", left: absent, a: "new", b: "new"},
		{name: "old version", damaged: "f", left: "v1", exit: core.ExitSkippy, a: "v2", b: "v1"},
		{name: "empty file in a copied directory", damaged: "d/e/file", left: "", exit: core.ExitSkippy, a: "nested", b: ""},
		{name: "empty moved file", damaged: "moved", left: "", moves: true, exit: core.ExitSkippy, a: "move me", b: ""},
		{name: "undamaged", damaged: "new", left: "new", a: "new", b: "new"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b, st := setup(t)
			options := map[string]string{}
			if tc.moves {
				options["movesexperimental"] = "true"
			}
			writeFile(t, filepath.Join(a, "f"), "v1")
			writeFile(t, filepath.Join(a, "move"), "move me")
			if code, out := runSync(t, a, b, st, options); code != 0 {
				t.Fatalf("seed exit %d\n%s", code, out)
			}
			writeFile(t, filepath.Join(a, "f"), "v2")
			writeFile(t, filepath.Join(a, "new"), "new")
			writeFile(t, filepath.Join(a, "d", "e", "file"), "nested")
			if err := os.Rename(filepath.Join(a, "move"), filepath.Join(a, "moved")); err != nil {
				t.Fatal(err)
			}
			killedRun(t, a, b, st, options)
			if tc.left == absent {
				if err := os.Remove(filepath.Join(b, tc.damaged)); err != nil {
					t.Fatal(err)
				}
			} else {
				writeFile(t, filepath.Join(b, tc.damaged), tc.left)
			}
			restartHost(t, a, b, st)
			first, second := a, b
			if tc.swap {
				first, second = b, a
			}
			if code, out := runSync(t, first, second, st, options); code != tc.exit {
				t.Fatalf("exit %d, want %d\n%s", code, tc.exit, out)
			}
			if got := readFile(t, filepath.Join(a, tc.damaged)); got != tc.a {
				t.Errorf("original = %q, want %q", got, tc.a)
			}
			if got := readFile(t, filepath.Join(b, tc.damaged)); got != tc.b {
				t.Errorf("copy = %q, want %q", got, tc.b)
			}
			if n := unflushed(t, a, b, st); n != 0 {
				t.Errorf("%d paths still listed", n)
			}
		})
	}
}

// Without a restart the copies are intact, so a killed run keeps its history,
// and so does a completed run after one: b's edit propagates instead of
// conflicting.
func TestHistorySurvivesWithoutLostData(t *testing.T) {
	for _, tc := range []struct {
		name            string
		killed, restart bool
	}{{"killed", true, false}, {"completed", false, false}, {"completed then restarted", false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			a, b, st := setup(t)
			writeFile(t, filepath.Join(a, "f"), "v1")
			if tc.killed {
				killedRun(t, a, b, st, nil)
			} else if code, out := runSync(t, a, b, st, nil); code != 0 {
				t.Fatalf("exit %d\n%s", code, out)
			}
			if n := unflushed(t, a, b, st); (n != 0) != tc.killed {
				t.Fatalf("%d paths listed", n)
			}
			if tc.restart {
				restartHost(t, a, b, st)
			}
			writeFile(t, filepath.Join(b, "f"), "edited")
			if code, out := runSync(t, a, b, st, nil); code != 0 {
				t.Fatalf("exit %d\n%s", code, out)
			}
			if got := readFile(t, filepath.Join(a, "f")); got != "edited" {
				t.Fatalf("a/f = %q", got)
			}
			if n := unflushed(t, a, b, st); n != 0 {
				t.Fatalf("%d paths still listed", n)
			}
		})
	}
}

type failingFlushTarget struct {
	replica.Target
	err error
}

func (t *failingFlushTarget) Flush([]string) error { return t.err }

func TestFailedFlush(t *testing.T) {
	failure := errors.New("input/output error")
	for _, tc := range []struct {
		name string
		err  error
		exit int // of a run after b was edited
	}{
		{"write error drops the history", failure, core.ExitSkippy},
		{"lost connection keeps it", &replica.ConnectionError{}, core.ExitPerfect},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b, st := setup(t)
			writeFile(t, filepath.Join(a, "f"), "v1")
			run, items := prepareRun(t, a, b, st, nil)
			if res := run.propagateItem(context.Background(), items[0]); !res.OK {
				t.Fatalf("%+v", res)
			}
			run.targets[1] = &failingFlushTarget{run.targets[1], tc.err}
			if err := run.flush(); errors.Is(err, failure) != errors.Is(tc.err, failure) {
				t.Fatalf("flush error %v", err)
			}
			run.arch.Close()
			writeFile(t, filepath.Join(b, "f"), "edited")
			if code, out := runSync(t, a, b, st, nil); code != tc.exit {
				t.Fatalf("exit %d, want %d\n%s", code, tc.exit, out)
			}
		})
	}
}
