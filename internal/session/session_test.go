package session

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/prefs"
)

// runSync executes one batch sync between two local dirs with an
// isolated state dir.
func runSync(t *testing.T, ra, rb, st string, extraOv map[string]string) (int, string) {
	t.Helper()
	ov := prefs.CliOverrides{"batch": {"true"}}
	for k, v := range extraOv {
		ov[k] = []string{v}
	}
	ctx := context.Background()
	s, err := Load(ctx, st, []string{ra, rb}, ov)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var buf bytes.Buffer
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

// Pilot: initial sync of a new file.
func TestPilotCreate(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "a.txt"), "hello")
	code, _ := runSync(t, ra, rb, st, nil)
	if code != core.ExitPerfect {
		t.Fatalf("exit %d", code)
	}
	if got := readFile(t, filepath.Join(rb, "a.txt")); got != "hello" {
		t.Fatalf("content %q", got)
	}
}

// Pilot: no-op second run.
func TestPilotNoop(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "a.txt"), "hello")
	runSync(t, ra, rb, st, nil)
	code, out := runSync(t, ra, rb, st, nil)
	if code != core.ExitPerfect {
		t.Fatalf("exit %d", code)
	}
	if !bytes.Contains([]byte(out), []byte("0 items will be synced")) {
		t.Fatalf("expected no-op run, got:\n%s", out)
	}
}

// Pilot: edit on either side propagates.
func TestPilotEditBothSides(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "a.txt"), "v1")
	runSync(t, ra, rb, st, nil)

	writeFile(t, filepath.Join(rb, "a.txt"), "v2")
	code, out := runSync(t, ra, rb, st, nil)
	if code != core.ExitPerfect {
		t.Fatalf("exit %d: %s", code, out)
	}
	if got := readFile(t, filepath.Join(ra, "a.txt")); got != "v2" {
		t.Fatalf("a.txt=%q want v2", got)
	}

	writeFile(t, filepath.Join(ra, "a.txt"), "v3")
	code, _ = runSync(t, ra, rb, st, nil)
	if code != core.ExitPerfect {
		t.Fatalf("exit %d", code)
	}
	if got := readFile(t, filepath.Join(rb, "a.txt")); got != "v3" {
		t.Fatalf("a.txt=%q want v3", got)
	}
}

// Conflict: both sides modified differently -> skipped, exit 1.
func TestConflict(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "f"), "x")
	runSync(t, ra, rb, st, nil)
	writeFile(t, filepath.Join(ra, "f"), "va")
	writeFile(t, filepath.Join(rb, "f"), "vb")
	code, out := runSync(t, ra, rb, st, nil)
	if code != core.ExitSkippy {
		t.Fatalf("exit %d, want %d", code, core.ExitSkippy)
	}
	if !bytes.Contains([]byte(out), []byte("<-?->")) {
		t.Fatalf("expected conflict marker, got:\n%s", out)
	}
	if readFile(t, filepath.Join(ra, "f")) != "va" || readFile(t, filepath.Join(rb, "f")) != "vb" {
		t.Fatal("conflict modified contents")
	}
}

// Deletion propagates.
func TestDeletePropagates(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "d"), "x")
	writeFile(t, filepath.Join(ra, "survivor"), "y")
	runSync(t, ra, rb, st, nil)
	os.Remove(filepath.Join(ra, "d"))
	code, _ := runSync(t, ra, rb, st, nil)
	if code != core.ExitPerfect {
		t.Fatalf("exit %d", code)
	}
	if _, err := os.Stat(filepath.Join(rb, "d")); !os.IsNotExist(err) {
		t.Fatal("d not deleted on rb")
	}
}

// Modified vs deleted -> conflict (conflicting updates), file preserved.
func TestDeleteVsModifyConflict(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "m"), "x")
	writeFile(t, filepath.Join(ra, "survivor"), "y")
	runSync(t, ra, rb, st, nil)
	os.Remove(filepath.Join(ra, "m"))
	writeFile(t, filepath.Join(rb, "m"), "newer")
	code, _ := runSync(t, ra, rb, st, nil)
	if code != core.ExitSkippy {
		t.Fatalf("exit %d, want %d", code, core.ExitSkippy)
	}
	if _, err := os.Stat(filepath.Join(rb, "m")); err != nil {
		t.Fatal("modified file lost")
	}
}

// Deleting the entire replica aborts under confirmbigdel (batch => fatal).
func TestConfirmBigDelBatchAborts(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "only"), "x")
	runSync(t, ra, rb, st, nil)
	os.Remove(filepath.Join(ra, "only"))
	code, out := runSync(t, ra, rb, st, nil)
	if code != core.ExitFatal {
		t.Fatalf("exit %d, want %d", code, core.ExitFatal)
	}
	if !bytes.Contains([]byte(out), []byte("completely emptied")) {
		t.Fatalf("expected emptied message:\n%s", out)
	}
	// nothing deleted on rb
	if _, err := os.Stat(filepath.Join(rb, "only")); err != nil {
		t.Fatal("file deleted despite abort")
	}
}

// New directory subtree copies recursively.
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

func TestDeleteStillRejectsIgnoredDestinationChildren(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "d/keep"), "included")
	if code, out := runSync(t, ra, rb, st, nil); code != core.ExitPerfect {
		t.Fatalf("initial sync exit %d: %s", code, out)
	}
	writeFile(t, filepath.Join(rb, "d/skip.log"), "must survive")
	if err := os.RemoveAll(filepath.Join(ra, "d")); err != nil {
		t.Fatal(err)
	}
	code, _ := runSync(t, ra, rb, st, map[string]string{"ignore": "Name *.log"})
	if code == core.ExitPerfect {
		t.Fatal("deleted destination directory despite an unapproved ignored child")
	}
	if got := readFile(t, filepath.Join(rb, "d/skip.log")); got != "must survive" {
		t.Fatalf("ignored destination data changed: %q", got)
	}
}

// Symlinks sync.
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

// ignore patterns exclude paths on both sides.
func TestIgnore(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "keep"), "k")
	writeFile(t, filepath.Join(ra, "skip.tmp"), "s")
	code, _ := runSync(t, ra, rb, st, map[string]string{"ignore": "Name *.tmp"})
	if code != core.ExitPerfect {
		t.Fatalf("exit %d", code)
	}
	if _, err := os.Stat(filepath.Join(rb, "skip.tmp")); !os.IsNotExist(err) {
		t.Fatal("ignored file was synced")
	}
	if _, err := os.Stat(filepath.Join(rb, "keep")); err != nil {
		t.Fatal("keep missing")
	}
}

// -prefer newer resolves content conflicts by mtime.
func TestPreferNewer(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "f"), "x")
	runSync(t, ra, rb, st, nil)
	writeFile(t, filepath.Join(ra, "f"), "old")
	// make rb's version newer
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
