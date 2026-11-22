package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFollowedDestinationUpdatesTargetAndPreservesLink(t *testing.T) {
	a, b, st := setup(t)
	writeFile(t, filepath.Join(a, "target"), "base")
	if err := os.Symlink("target", filepath.Join(a, "link")); err != nil {
		t.Fatal(err)
	}
	ov := map[string]string{"follow": "Name link"}
	if code, out := runSync(t, a, b, st, ov); code != 0 {
		t.Fatal(code, out)
	}
	writeFile(t, filepath.Join(b, "link"), "remote edit")
	if code, out := runSync(t, a, b, st, ov); code != 0 {
		t.Fatalf("reverse update %d: %s", code, out)
	}
	if got := readFile(t, filepath.Join(a, "target")); got != "remote edit" {
		t.Fatal(got)
	}
	if got, err := os.Readlink(filepath.Join(a, "link")); err != nil || got != "target" {
		t.Fatalf("link replaced: %q %v", got, err)
	}
}

func TestFollowedExternalDirectoryCanBeCopied(t *testing.T) {
	a, b, st := setup(t)
	external := t.TempDir()
	writeFile(t, filepath.Join(external, "f"), "external data")
	if err := os.Symlink(external, filepath.Join(a, "link")); err != nil {
		t.Fatal(err)
	}
	if code, out := runSync(t, a, b, st, map[string]string{"follow": "Name link"}); code != 0 {
		t.Fatalf("followed directory %d: %s", code, out)
	}
	if readFile(t, filepath.Join(b, "link/f")) != "external data" {
		t.Fatal("missing followed child")
	}
}
