package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writableTree(root string) {
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err == nil && info.IsDir() {
			_ = os.Chmod(p, 0o700)
		}
		return nil
	})
}

func TestReadonlyDirectoriesFinalizeAfterChildren(t *testing.T) {
	a, b, st := setup(t)
	defer writableTree(a)
	defer writableTree(b)
	writeFile(t, filepath.Join(a, "d/sub/f"), "data")
	writeFile(t, filepath.Join(a, "keep"), "keep")
	for _, p := range []string{"d/sub", "d"} {
		if err := os.Chmod(filepath.Join(a, p), 0o555); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(filepath.Join(a, p), time.Unix(1000, 0), time.Unix(1000, 0)); err != nil {
			t.Fatal(err)
		}
	}
	ov := map[string]string{"times": "true"}
	if code, out := runSync(t, a, b, st, ov); code != 0 {
		t.Fatalf("copy %d: %s", code, out)
	}
	if readFile(t, filepath.Join(b, "d/sub/f")) != "data" {
		t.Fatal("missing child")
	}
	for _, p := range []string{"d", "d/sub"} {
		info, err := os.Stat(filepath.Join(b, p))
		if err != nil || info.Mode().Perm() != 0o555 {
			t.Fatalf("final permissions: %v %v", info, err)
		}
	}
	if code, out := runSync(t, a, b, st, ov); code != 0 || !strings.Contains(out, "0 items will be synced") {
		t.Fatalf("repeat %d: %s", code, out)
	}
	writableTree(a)
	os.RemoveAll(filepath.Join(a, "d"))
	if code, out := runSync(t, a, b, st, ov); code != 0 {
		t.Fatalf("readonly delete %d: %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(b, "d")); !os.IsNotExist(err) {
		t.Fatal("readonly destination not removed")
	}
}
