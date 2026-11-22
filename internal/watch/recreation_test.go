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
	backend, err := New("fsnotify", root)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	b := backend.(*fsBackend)
	os.Remove(dir)
	waitEvent(t, b.Events(), "d")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	watched := false
	for time.Now().Before(deadline) {
		for _, p := range b.w.WatchList() {
			if p == dir {
				watched = true
			}
		}
		if watched {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !watched {
		t.Fatal("recreated directory was not registered again")
	}
	if err := os.WriteFile(filepath.Join(dir, "child"), []byte("new data"), 0o600); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, b.Events(), "d/child")
}
