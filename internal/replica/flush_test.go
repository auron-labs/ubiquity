package replica_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/replica"
)

func TestFlush(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "d", "f"), "data")
	outside := filepath.Join(t.TempDir(), "target")
	writeFile(t, outside, "data")
	for name, target := range map[string]string{"followed": outside, "dangling": "missing"} {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "unreadable"), nil, 0); err != nil {
		t.Fatal(err)
	}
	local := &replica.Local{RootPath: root}
	for name, target := range map[string]replica.Target{"local": local, "remote": dialServer(t, root)} {
		t.Run(name, func(t *testing.T) {
			if target.BootID() == "" || target.BootID() != local.BootID() {
				t.Errorf("boot %q, want %q", target.BootID(), local.BootID())
			}
			// Paths can be gone again by the time they are flushed.
			paths := []string{"", "d/f", "followed", "dangling", "unreadable", "gone/deeper/f"}
			if err := target.Flush(paths); err != nil {
				t.Error(err)
			}
		})
	}
	missing := &replica.Local{RootPath: filepath.Join(root, "unmounted")}
	if err := missing.Flush([]string{"f"}); err == nil {
		t.Error("flushed a replica whose root is missing")
	}
}
