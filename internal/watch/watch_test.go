package watch

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func waitEvent(t *testing.T, ch <-chan Event, wantPath string) Event {
	t.Helper()
	deadline := time.After(8 * time.Second)
	var last Event
	for {
		select {
		case e := <-ch:
			last = e
			if e.Stale {
				t.Fatalf("unexpected stale event")
			}
			if wantPath == "" || e.Path == wantPath {
				return e
			}
		case <-deadline:
			t.Fatalf("timed out waiting for event %q (last=%+v)", wantPath, last)
		}
	}
}

func TestFSNotifyRecursive(t *testing.T) {
	root := t.TempDir()
	b, err := New("fsnotify", root)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()

	// New dir created AFTER watch start must be watched too.
	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, b.Events(), "sub")

	f := filepath.Join(sub, "f.txt")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := waitEvent(t, b.Events(), "")
	if got.Stale {
		t.Fatal("stale")
	}
	if got.Path != "sub/f.txt" && got.Path != "sub" {
		// create of file inside freshly-watched dir
		waitEvent(t, b.Events(), "sub/f.txt")
	}
}

// A directory moved into the root whose subtree cannot be watched must force
// a rescan; otherwise changes inside it go unnoticed.
func TestFSNotifyUnwatchableSubtreeIsStale(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can watch unreadable directories")
	}
	root := t.TempDir()
	b, err := New("fsnotify", root)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	outside := filepath.Join(t.TempDir(), "d")
	locked := filepath.Join(outside, "locked")
	if err := os.MkdirAll(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, "d", "locked"), 0o755) })
	if err := os.Rename(outside, filepath.Join(root, "d")); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(8 * time.Second)
	for {
		select {
		case e := <-b.Events():
			if e.Stale {
				if e.Err == nil {
					t.Fatal("stale event lost the watch error")
				}
				return
			}
		case <-deadline:
			t.Fatal("unwatched subtree did not force a rescan")
		}
	}
}

func TestFSNotifyTmpFiltered(t *testing.T) {
	root := t.TempDir()
	b, err := New("fsnotify", root)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err := os.WriteFile(filepath.Join(root, ".unison.x.unison.tmp"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// give the loop a moment; no event should be delivered
	select {
	case e := <-b.Events():
		if !e.Stale {
			t.Fatalf("tmp file event leaked: %+v", e)
		}
	case <-time.After(500 * time.Millisecond):
	}
}

func TestWatchmanBackend(t *testing.T) {
	if _, err := exec.LookPath("watchman"); err != nil {
		t.Skip("watchman not installed")
	}
	root := t.TempDir()
	b, err := New("watchman", root)
	if err != nil {
		t.Fatalf("watchman backend: %v", err)
	}
	defer b.Close()
	// Watchman versions differ on whether an empty initial result emits a
	// PDU. Accept required rescan notices, but still require the file event.

	if err := os.WriteFile(filepath.Join(root, "wm.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(8 * time.Second)
	for {
		select {
		case event := <-b.Events():
			if !event.Stale && event.Path == "wm.txt" {
				return
			}
		case <-deadline:
			t.Fatal("missing Watchman file event")
		}
	}
}
