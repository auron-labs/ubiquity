package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRegularFileRootsConflict(t *testing.T) {
	a, b, st := setup(t)
	a, b = filepath.Join(a, "f"), filepath.Join(b, "f")
	writeFile(t, a, "left")
	writeFile(t, b, "right")
	if code, out := runSync(t, a, b, st, nil); code != 1 {
		t.Fatalf("file roots must conflict: %d %s", code, out)
	}
	if readFile(t, a) != "left" || readFile(t, b) != "right" {
		t.Fatal("conflict changed files")
	}
}

func TestRegularFileRootsSynchronizeAndTrackDeletion(t *testing.T) {
	a, b, st := setup(t)
	a, b = filepath.Join(a, "f"), filepath.Join(b, "f")
	writeFile(t, a, "initial")
	if code, out := runSync(t, a, b, st, nil); code != 0 {
		t.Fatalf("create %d: %s", code, out)
	}
	if readFile(t, b) != "initial" {
		t.Fatal("initial contents lost")
	}
	if code, out := runSync(t, a, b, st, nil); code != 0 || !strings.Contains(out, "0 items will be synced") {
		t.Fatalf("repeat %d: %s", code, out)
	}
	writeFile(t, b, "reverse edit")
	if code, out := runSync(t, a, b, st, nil); code != 0 {
		t.Fatalf("update %d: %s", code, out)
	}
	if readFile(t, a) != "reverse edit" {
		t.Fatal("reverse update lost")
	}
	os.Remove(a)
	if code, out := runSync(t, a, b, st, nil); code != 3 || !strings.Contains(out, "completely emptied") {
		t.Fatalf("file-root deletion must abort %d: %s", code, out)
	}
	if readFile(t, b) != "reverse edit" {
		t.Fatal("aborted run changed the other root")
	}
	if code, out := runSync(t, a, b, st, map[string]string{"confirmbigdel": "false"}); code != 0 {
		t.Fatalf("file-root deletion %d: %s", code, out)
	}
	if _, err := os.Stat(b); !os.IsNotExist(err) {
		t.Fatal("root file not deleted")
	}
}
