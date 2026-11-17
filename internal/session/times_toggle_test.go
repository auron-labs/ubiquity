package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func setMtime(t *testing.T, p string, sec int64) {
	t.Helper()
	mt := time.Unix(sec, 0)
	if err := os.Chtimes(p, mt, mt); err != nil {
		t.Fatal(err)
	}
}

func mtimeOf(t *testing.T, p string) int64 {
	t.Helper()
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return info.ModTime().Unix()
}

// An archive entry recorded while times were not synchronized is NotSynced
// (props.ml:464), so enabling times reports a property change on both sides.
func TestEnablingTimesReportsPropertiesChangedOnBothSides(t *testing.T) {
	a, b, st := setup(t)
	times := map[string]string{"times": "true"}
	writeFile(t, filepath.Join(a, "f"), "content")
	setMtime(t, filepath.Join(a, "f"), 1700000000)
	if code, out := runSync(t, a, b, st, nil); code != 0 {
		t.Fatalf("initial sync %d: %s", code, out)
	}
	if mtimeOf(t, filepath.Join(b, "f")) == 1700000000 {
		t.Fatal("copy without times must not carry the source time")
	}

	code, out := runSync(t, a, b, st, times)
	if code != 1 || !strings.Contains(out, "properties changed on both sides") {
		t.Fatalf("enabling times with differing mtimes: code %d, want conflict:\n%s", code, out)
	}
	if got := mtimeOf(t, filepath.Join(a, "f")); got != 1700000000 {
		t.Fatalf("conflicted file's time changed to %d", got)
	}

	// Equal times make the property changes identical, which only refreshes
	// the archives as Synced.
	setMtime(t, filepath.Join(b, "f"), 1700000000)
	if code, out := runSync(t, a, b, st, times); code != 0 || strings.Contains(out, "properties changed") {
		t.Fatalf("equal times %d:\n%s", code, out)
	}
	setMtime(t, filepath.Join(a, "f"), 1700000500)
	if code, out := runSync(t, a, b, st, times); code != 0 {
		t.Fatalf("time update %d:\n%s", code, out)
	}
	if got := mtimeOf(t, filepath.Join(b, "f")); got != 1700000500 {
		t.Fatalf("synced time not propagated: %d", got)
	}
}

// A file whose archive entry is Synced stays Synced when times are turned off
// and on again (props.ml:516-519, setTime keeps the entry's constructor).
func TestSyncedTimesSurviveDisablingTimes(t *testing.T) {
	a, b, st := setup(t)
	times := map[string]string{"times": "true"}
	writeFile(t, filepath.Join(a, "f"), "content")
	setMtime(t, filepath.Join(a, "f"), 1700000000)
	if code, out := runSync(t, a, b, st, times); code != 0 {
		t.Fatalf("initial sync %d: %s", code, out)
	}
	if code, out := runSync(t, a, b, st, nil); code != 0 {
		t.Fatalf("times off %d: %s", code, out)
	}
	setMtime(t, filepath.Join(a, "f"), 1700000500)
	if code, out := runSync(t, a, b, st, times); code != 0 {
		t.Fatalf("times on again %d:\n%s", code, out)
	}
	if got := mtimeOf(t, filepath.Join(b, "f")); got != 1700000500 {
		t.Fatalf("synced time not propagated: %d", got)
	}
}

// Propagating a directory's properties with times off leaves the Synced
// entries below it alone: setProp updates the archive without stripArchive
// (update.ml:3083-3095).
func TestDirectoryPropertiesWithTimesOffKeepSyncedEntries(t *testing.T) {
	a, b, st := setup(t)
	times := map[string]string{"times": "true"}
	writeFile(t, filepath.Join(a, "d", "f"), "content")
	setMtime(t, filepath.Join(a, "d", "f"), 1700000000)
	if code, out := runSync(t, a, b, st, times); code != 0 {
		t.Fatalf("initial sync %d: %s", code, out)
	}
	if err := os.Chmod(filepath.Join(a, "d"), 0o700); err != nil {
		t.Fatal(err)
	}
	if code, out := runSync(t, a, b, st, nil); code != 0 {
		t.Fatalf("directory update %d: %s", code, out)
	}
	setMtime(t, filepath.Join(a, "d", "f"), 1700000500)
	if code, out := runSync(t, a, b, st, times); code != 0 {
		t.Fatalf("time update %d:\n%s", code, out)
	}
	if got := mtimeOf(t, filepath.Join(b, "d", "f")); got != 1700000500 {
		t.Fatalf("synced time not propagated: %d", got)
	}
}

// Propagating properties from the side whose content is unchanged carries
// the archived descriptor, so both entries stay Synced even with times off.
func TestForcedPropertiesFromUnchangedSideKeepSyncedEntries(t *testing.T) {
	a, b, st := setup(t)
	times := map[string]string{"times": "true"}
	writeFile(t, filepath.Join(a, "f"), "content")
	setMtime(t, filepath.Join(a, "f"), 1700000000)
	if code, out := runSync(t, a, b, st, times); code != 0 {
		t.Fatalf("initial sync %d: %s", code, out)
	}
	if err := os.Chmod(filepath.Join(b, "f"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := runSync(t, a, b, st, map[string]string{"force": a}); code != 0 {
		t.Fatalf("forced props %d: %s", code, out)
	}
	setMtime(t, filepath.Join(b, "f"), 1700000500)
	if code, out := runSync(t, a, b, st, times); code != 0 {
		t.Fatalf("time update %d:\n%s", code, out)
	}
	if got := mtimeOf(t, filepath.Join(a, "f")); got != 1700000500 {
		t.Fatalf("synced time not propagated: %d", got)
	}
}
