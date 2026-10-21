package daemon

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/session"
	"github.com/aaronflorey/unison-rs/internal/watch"
)

// setup creates two local roots and an isolated state dir.
func setup(t *testing.T) (ra, rb, st string) {
	t.Helper()
	base := t.TempDir()
	ra = filepath.Join(base, "a")
	rb = filepath.Join(base, "b")
	st = filepath.Join(base, "state")
	for _, d := range []string{ra, rb, st} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return
}

func writeFile(t *testing.T, p, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fileEq(p, want string) bool {
	b, err := os.ReadFile(p)
	return err == nil && string(b) == want
}

// waitFor polls cond until it holds or the timeout expires.
func waitFor(t *testing.T, timeout time.Duration, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out (%s) waiting for: %s", timeout, msg)
}

// mkSettings returns a mk func building batch-mode settings for the
// two roots (default profile — no pkl evaluator needed).
func mkSettings(t *testing.T, st, ra, rb string) func() *session.Settings {
	t.Helper()
	ov := prefs.CliOverrides{"batch": {"true"}}
	return func() *session.Settings {
		s, err := session.Load(context.Background(), st, []string{ra, rb}, ov)
		if err != nil {
			t.Logf("session.Load: %v", err)
			return nil
		}
		return s
	}
}

// startDaemon launches Loop in the background and returns a stop func
// that cancels and waits for the return code.
func startDaemon(t *testing.T, p Params, mk func() *session.Settings) (stop func() int, logs *bytes.Buffer) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	var buf bytes.Buffer
	done := make(chan int, 1)
	go func() { done <- Loop(ctx, p, mk, &buf, &buf) }()
	return func() int {
		cancel()
		select {
		case code := <-done:
			return code
		case <-time.After(20 * time.Second):
			t.Fatal("daemon did not shut down")
			return -1
		}
	}, &buf
}

// A file written on side A must reach side B via watcher events, long
// before the (hour-long) poll interval would fire — proof the run was
// watch-driven (plan §6).
func TestDaemonWatchDriven(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "seed"), "v0")
	mk := mkSettings(t, st, ra, rb)
	stop, logs := startDaemon(t, Params{
		Backend:  "fsnotify",
		Poll:     time.Hour,
		Debounce: 50 * time.Millisecond,
		Rescan:   0,
	}, mk)

	// Startup run must sync the seed file.
	waitFor(t, 15*time.Second, func() bool { return fileEq(filepath.Join(rb, "seed"), "v0") }, "initial sync")

	// Watch-driven: a new file appears without waiting for the poll.
	writeFile(t, filepath.Join(ra, "watched.txt"), "hello")
	waitFor(t, 15*time.Second, func() bool {
		return fileEq(filepath.Join(rb, "watched.txt"), "hello")
	}, "watch-driven sync")

	if code := stop(); code != core.ExitPerfect {
		t.Fatalf("daemon exit %d; logs:\n%s", code, logs)
	}
}

// With watchBackend="none" nothing is watched: only the poll interval
// drives reruns.
func TestDaemonPollOnly(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "seed"), "v0")
	mk := mkSettings(t, st, ra, rb)
	poll, err := ParseRepeat("1")
	if err != nil {
		t.Fatal(err)
	}
	stop, logs := startDaemon(t, Params{
		Backend: "none",
		Poll:    poll,
	}, mk)
	waitFor(t, 15*time.Second, func() bool { return fileEq(filepath.Join(rb, "seed"), "v0") }, "initial sync")

	writeFile(t, filepath.Join(ra, "polled.txt"), "tick")
	waitFor(t, 10*time.Second, func() bool {
		return fileEq(filepath.Join(rb, "polled.txt"), "tick")
	}, "poll-driven sync")

	if code := stop(); code != core.ExitPerfect {
		t.Fatalf("daemon exit %d; logs:\n%s", code, logs)
	}
}

// The watchman backend drives the same loop; skipped when the binary
// is absent (plan §6 — optional backend).
func TestDaemonWatchmanBackend(t *testing.T) {
	if _, err := exec.LookPath("watchman"); err != nil {
		t.Skip("watchman not installed")
	}
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "seed"), "v0")
	mk := mkSettings(t, st, ra, rb)
	stop, logs := startDaemon(t, Params{
		Backend:  "watchman",
		Poll:     time.Hour,
		Debounce: 50 * time.Millisecond,
	}, mk)
	waitFor(t, 15*time.Second, func() bool { return fileEq(filepath.Join(rb, "seed"), "v0") }, "initial sync")

	// Give watchman's subscription a moment to settle before writing.
	time.Sleep(2 * time.Second)
	writeFile(t, filepath.Join(ra, "wm.txt"), "watchman!")
	waitFor(t, 20*time.Second, func() bool {
		return fileEq(filepath.Join(rb, "wm.txt"), "watchman!")
	}, "watchman-driven sync")

	if code := stop(); code != core.ExitPerfect {
		t.Fatalf("daemon exit %d; logs:\n%s", code, logs)
	}
}

// After daemon syncs, the archive DB must hold runs and ops rows
// (plan §6 statistics).
func TestDaemonStats(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "stat.txt"), "data")
	mk := mkSettings(t, st, ra, rb)
	stop, logs := startDaemon(t, Params{
		Backend:  "none",
		Poll:     time.Hour,
		Debounce: 50 * time.Millisecond,
	}, mk)
	waitFor(t, 15*time.Second, func() bool { return fileEq(filepath.Join(rb, "stat.txt"), "data") }, "sync")
	r1, err := session.ParseRoot(ra)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := session.ParseRoot(rb)
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", session.ArchivePath(st, r1.Canon, r2.Canon))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	waitFor(t, 15*time.Second, func() bool {
		var n int
		return db.QueryRow(`SELECT COUNT(*) FROM runs`).Scan(&n) == nil && n > 0
	}, "completed run statistics")
	if code := stop(); code != core.ExitPerfect {
		t.Fatalf("daemon exit %d; logs:\n%s", code, logs)
	}

	var nRuns, nOps int
	if err := db.QueryRow(`SELECT COUNT(*) FROM runs`).Scan(&nRuns); err != nil {
		t.Fatalf("runs query: %v", err)
	}
	if nRuns < 1 {
		t.Fatal("no runs rows recorded")
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM ops`).Scan(&nOps); err != nil {
		t.Fatalf("ops query: %v", err)
	}
	if nOps < 1 {
		t.Fatal("no ops rows recorded")
	}
	var action, dir, status string
	var bytes int64
	if err := db.QueryRow(
		`SELECT action, direction, bytes, status FROM ops WHERE path='stat.txt' LIMIT 1`,
	).Scan(&action, &dir, &bytes, &status); err != nil {
		t.Fatalf("ops row for stat.txt: %v", err)
	}
	if action != "copy" || dir != "---->" || status != "ok" || bytes != 4 {
		t.Fatalf("unexpected ops row: action=%q dir=%q bytes=%d status=%q",
			action, dir, bytes, status)
	}
	var exitCode, files int
	if err := db.QueryRow(`SELECT exit_code, files FROM runs ORDER BY id DESC LIMIT 1`).Scan(&exitCode, &files); err != nil {
		t.Fatalf("runs row: %v", err)
	}
	if exitCode != 0 {
		t.Fatalf("last run exit_code=%d, want 0", exitCode)
	}
}

// The scheduler coalesces a notification burst into ONE run, while a
// Stale event runs immediately (lost events need a full rescan).
func TestDebounceCoalescesAndStale(t *testing.T) {
	events := make(chan watch.Event, 128)
	var mu sync.Mutex
	var runs []string
	run := func(reason string) {
		mu.Lock()
		runs = append(runs, reason)
		mu.Unlock()
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	p := Params{Debounce: 60 * time.Millisecond}
	go func() {
		schedule(ctx, p, events, false, run, slog.New(slog.NewTextHandler(io.Discard, nil)))
		close(done)
	}()

	count := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(runs)
	}
	reasons := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string{}, runs...)
	}

	// A 25-event burst must collapse into a single "events" run.
	for i := 0; i < 25; i++ {
		events <- watch.Event{Path: fmt.Sprintf("f%d", i)}
	}
	waitFor(t, 5*time.Second, func() bool { return count() >= 1 }, "debounced run")
	if got := reasons(); len(got) != 1 || got[0] != "events" {
		t.Fatalf("runs after burst = %v, want [events]", got)
	}

	// Stale bypasses the debounce window entirely.
	events <- watch.Event{Stale: true}
	waitFor(t, 5*time.Second, func() bool { return count() >= 2 }, "stale run")
	if got := reasons(); len(got) != 2 || got[1] != "stale" {
		t.Fatalf("runs = %v, want [events stale]", got)
	}

	// No further runs without triggers.
	time.Sleep(300 * time.Millisecond)
	if n := count(); n != 2 {
		t.Fatalf("%d runs; want 2", n)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("schedule did not return on cancel")
	}
}

func TestParseRepeat(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want time.Duration
		err  bool
	}{
		{"", 0, false},
		{"watch", 0, false},
		{"watch+30", 30 * time.Second, false},
		{"1", time.Second, false},
		{"3600", time.Hour, false},
		{"abc", 0, true},
		{"-5", 0, true},
		{"watch+", 0, true},
		{"watchx", 0, true},
		{"+5", 0, true},
	} {
		got, err := ParseRepeat(tc.in)
		if tc.err {
			if err == nil {
				t.Errorf("ParseRepeat(%q): expected error, got %v", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseRepeat(%q): %v", tc.in, err)
		} else if got != tc.want {
			t.Errorf("ParseRepeat(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
