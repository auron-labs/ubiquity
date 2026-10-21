package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeletingWildcardDirectoryPreservesSiblingHistory(t *testing.T) {
	a, b, st := setup(t)
	writeFile(t, filepath.Join(a, "a_/f"), "doomed")
	writeFile(t, filepath.Join(a, "ab/f"), "preserve history")
	writeFile(t, filepath.Join(a, "keep"), "keep")
	if code, out := runSync(t, a, b, st, nil); code != 0 {
		t.Fatalf("seed %d: %s", code, out)
	}
	os.RemoveAll(filepath.Join(a, "a_"))
	if code, out := runSync(t, a, b, st, nil); code != 0 {
		t.Fatalf("directory deletion %d: %s", code, out)
	}
	os.Remove(filepath.Join(a, "ab/f"))
	if code, out := runSync(t, a, b, st, nil); code != 0 {
		t.Fatalf("file deletion %d: %s", code, out)
	}
	for _, root := range []string{a, b} {
		if _, err := os.Stat(filepath.Join(root, "ab/f")); !os.IsNotExist(err) {
			t.Fatalf("deleted sibling file resurrected: %s", root)
		}
	}
}
