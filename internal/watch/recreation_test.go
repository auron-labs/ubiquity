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
	os.Mkdir(dir, 0700)
	backend, err := New("fsnotify", root)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	b := backend.(*fsBackend)
	os.Remove(dir)
	waitEvent(t, b.Events(), "d")
	os.Mkdir(dir, 0700)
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
	os.WriteFile(filepath.Join(dir, "child"), []byte("new data"), 0600)
	waitEvent(t, b.Events(), "d/child")
}
