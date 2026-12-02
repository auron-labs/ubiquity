package session

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/trace"
)

// loadBatch loads batch settings for two local dirs with an isolated state
// dir, logging to console as the command line does.
func loadBatch(t *testing.T, console io.Writer, a, b, st string, extra map[string]string) (context.Context, *Settings) {
	t.Helper()
	ov := prefs.CliOverrides{"batch": {"true"}}
	for k, v := range extra {
		ov[k] = []string{v}
	}
	logger := trace.New(st, console)
	t.Cleanup(logger.Close)
	ctx := trace.WithLogger(context.Background(), logger)
	s, err := Load(ctx, st, []string{a, b}, ov)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return ctx, s
}

// runSync executes one batch sync between two local dirs with an
// isolated state dir.
func runSync(t *testing.T, ra, rb, st string, extraOv map[string]string) (int, string) {
	t.Helper()
	var buf bytes.Buffer
	ctx, s := loadBatch(t, &buf, ra, rb, st, extraOv)
	code := Run(ctx, s, &buf, &buf)
	return code, buf.String()
}

func setup(t *testing.T) (ra, rb, st string) {
	t.Helper()
	base := t.TempDir()
	ra = filepath.Join(base, "a")
	rb = filepath.Join(base, "b")
	st = filepath.Join(base, "state")
	for _, dir := range []string{ra, rb, st} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return string(b)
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

func TestDeleteVsModifyConflict(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "m"), "x")
	writeFile(t, filepath.Join(ra, "survivor"), "y")
	if code, out := runSync(t, ra, rb, st, nil); code != core.ExitPerfect {
		t.Fatalf("initial sync exit %d: %s", code, out)
	}
	if err := os.Remove(filepath.Join(ra, "m")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(rb, "m"), "newer")
	code, _ := runSync(t, ra, rb, st, nil)
	if code != core.ExitSkippy {
		t.Fatalf("exit %d, want %d", code, core.ExitSkippy)
	}
	if _, err := os.Stat(filepath.Join(rb, "m")); err != nil {
		t.Fatal("modified file lost")
	}
}

func TestDirSubtree(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "d/x/y"), "deep")
	code, _ := runSync(t, ra, rb, st, nil)
	if code != core.ExitPerfect {
		t.Fatalf("exit %d", code)
	}
	if got := readFile(t, filepath.Join(rb, "d/x/y")); got != "deep" {
		t.Fatalf("content %q", got)
	}
}

// links=false skips a symlink that replaced an archived directory; the
// directory's archived children are not deletions (fileinfo.ml shouldIgnore).
func TestLinksOffKeepsHistoryBeneathSkippedSymlink(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "d/x"), "x")
	writeFile(t, filepath.Join(ra, "keep"), "k")
	if code, out := runSync(t, ra, rb, st, nil); code != core.ExitPerfect {
		t.Fatalf("exit %d: %s", code, out)
	}
	elsewhere := t.TempDir()
	writeFile(t, filepath.Join(elsewhere, "x"), "x")
	if err := os.RemoveAll(filepath.Join(ra, "d")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(ra, "d")); err != nil {
		t.Fatal(err)
	}
	if code, out := runSync(t, ra, rb, st, map[string]string{"links": "false"}); code != core.ExitPerfect {
		t.Fatalf("exit %d: %s", code, out)
	}
	if got := readFile(t, filepath.Join(rb, "d/x")); got != "x" {
		t.Fatalf("d/x=%q", got)
	}
}

func TestDirSubtreeHonorsIgnoreAndLinksOff(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "d/keep"), "included")
	writeFile(t, filepath.Join(ra, "d/skip.log"), "ignored")
	if err := os.Symlink("keep", filepath.Join(ra, "d/skip-link")); err != nil {
		t.Fatal(err)
	}
	code, out := runSync(t, ra, rb, st, map[string]string{"ignore": "Name *.log", "links": "false"})
	if code != core.ExitPerfect {
		t.Fatalf("exit %d: %s", code, out)
	}
	if got := readFile(t, filepath.Join(rb, "d/keep")); got != "included" {
		t.Fatalf("keep=%q", got)
	}
	for _, name := range []string{"skip.log", "skip-link"} {
		if _, err := os.Lstat(filepath.Join(rb, "d", name)); !os.IsNotExist(err) {
			t.Fatalf("excluded path %s was copied", name)
		}
	}
}

func TestDirSubtreeHonorsRootRelativeIgnore(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "d/keep"), "included")
	writeFile(t, filepath.Join(ra, "d/skip"), "ignored")
	code, out := runSync(t, ra, rb, st, map[string]string{"ignore": "Path d/skip"})
	if code != core.ExitPerfect {
		t.Fatalf("exit %d: %s", code, out)
	}
	if got := readFile(t, filepath.Join(rb, "d/keep")); got != "included" {
		t.Fatalf("keep=%q", got)
	}
	if _, err := os.Lstat(filepath.Join(rb, "d/skip")); !os.IsNotExist(err) {
		t.Fatal("root-relative ignored path was copied")
	}
}

func TestSetPropsAllowsIgnoredChildren(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "d/keep"), "included")
	if code, out := runSync(t, ra, rb, st, nil); code != core.ExitPerfect {
		t.Fatalf("initial sync exit %d: %s", code, out)
	}
	writeFile(t, filepath.Join(ra, "d/skip.log"), "ignored source")
	writeFile(t, filepath.Join(rb, "d/skip.log"), "ignored destination")
	if err := os.Chmod(filepath.Join(ra, "d"), 0o700); err != nil {
		t.Fatal(err)
	}
	code, out := runSync(t, ra, rb, st, map[string]string{"ignore": "Name *.log"})
	if code != core.ExitPerfect {
		t.Fatalf("metadata sync exit %d: %s", code, out)
	}
	info, err := os.Stat(filepath.Join(rb, "d"))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o700 {
		t.Fatalf("directory permissions=%#o, want 0700", got)
	}
}

func TestDeleteRemovesIgnoredDestinationChildren(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "d/keep"), "included")
	writeFile(t, filepath.Join(ra, "other"), "keeps the root non-empty")
	if code, out := runSync(t, ra, rb, st, nil); code != core.ExitPerfect {
		t.Fatalf("initial sync exit %d: %s", code, out)
	}
	writeFile(t, filepath.Join(rb, "d/skip.log"), "ignored")
	if err := os.RemoveAll(filepath.Join(ra, "d")); err != nil {
		t.Fatal(err)
	}
	code, out := runSync(t, ra, rb, st, map[string]string{"ignore": "Name *.log"})
	if code != core.ExitPerfect {
		t.Fatalf("delete sync exit %d: %s", code, out)
	}
	if _, err := os.Lstat(filepath.Join(rb, "d")); !os.IsNotExist(err) {
		t.Fatalf("destination directory survived: %v", err)
	}
}

func TestSymlink(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "tgt"), "data")
	if err := os.Symlink("tgt", filepath.Join(ra, "lnk")); err != nil {
		t.Fatal(err)
	}
	code, _ := runSync(t, ra, rb, st, nil)
	if code != core.ExitPerfect {
		t.Fatalf("exit %d", code)
	}
	got, err := os.Readlink(filepath.Join(rb, "lnk"))
	if err != nil || got != "tgt" {
		t.Fatalf("symlink: %q %v", got, err)
	}
}

func TestPreferNewer(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "f"), "x")
	if code, out := runSync(t, ra, rb, st, nil); code != core.ExitPerfect {
		t.Fatalf("initial sync exit %d: %s", code, out)
	}
	writeFile(t, filepath.Join(ra, "f"), "old")
	writeFile(t, filepath.Join(rb, "f"), "new")
	past := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(ra, "f"), past, past); err != nil {
		t.Fatal(err)
	}
	code, _ := runSync(t, ra, rb, st, map[string]string{"prefer": "newer", "times": "true"})
	if code != core.ExitPerfect {
		t.Fatalf("exit %d", code)
	}
	if got := readFile(t, filepath.Join(ra, "f")); got != "new" {
		t.Fatalf("prefer newer failed: %q", got)
	}
}
