package session

import (
	"path/filepath"
	"testing"
)

func TestIgnoredParentPreservesDescendantHistory(t *testing.T) {
	a, b, st := setup(t)
	writeFile(t, filepath.Join(a, "d/f"), "base")
	writeFile(t, filepath.Join(a, "keep"), "keep")
	if code, out := runSync(t, a, b, st, nil); code != 0 {
		t.Fatalf("seed %d: %s", code, out)
	}
	if code, out := runSync(t, a, b, st, map[string]string{"ignore": "Path d"}); code != 0 {
		t.Fatalf("ignored %d: %s", code, out)
	}
	writeFile(t, filepath.Join(a, "d/f"), "one-sided edit")
	if code, out := runSync(t, a, b, st, nil); code != 0 {
		t.Fatalf("ignored history lost: %d %s", code, out)
	}
	if got := readFile(t, filepath.Join(b, "d/f")); got != "one-sided edit" {
		t.Fatalf("edit not propagated: %q", got)
	}
}
