package watch

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFSNotifyRecreatedDirectoryRetainsCoverage(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "d")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	b, err := New("fsnotify", root)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	os.Remove(dir)
	waitEvent(t, b.Events(), "d")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	// The new directory is registered asynchronously; rewrite the child
	// until its event shows that the recreated directory is watched.
	deadline := time.After(8 * time.Second)
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		if err := os.WriteFile(filepath.Join(dir, "child"), []byte("new data"), 0o600); err != nil {
			t.Fatal(err)
		}
		select {
		case e := <-b.Events():
			if e.Stale {
				t.Fatal("unexpected stale event")
			}
			if e.Path == "d/child" {
				return
			}
		case <-tick.C:
		case <-deadline:
			t.Fatal("recreated directory was not watched again")
		}
	}
}
