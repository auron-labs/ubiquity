package session

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/state"
)

func TestEqualCheckpointSupersedesCaseRenameRefresh(t *testing.T) {
	a, b, st := setup(t)
	for _, root := range []string{a, b} {
		writeFile(t, filepath.Join(root, "name"), "original")
	}
	if code, out := runSync(t, a, b, st, nil); code != 0 {
		t.Fatalf("seed exit=%d\n%s", code, out)
	}
	for _, root := range []string{a, b} {
		if err := os.Rename(filepath.Join(root, "name"), filepath.Join(root, "NAME")); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(root, "NAME"), "identical new contents")
	}
	if code, out := runSync(t, a, b, st, map[string]string{"ignorecase": "true"}); code != 0 {
		t.Fatalf("sync exit=%d\n%s", code, out)
	}
	path := archivePath(t, st, a, b)
	archive, err := state.Open(path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	root1, root2, err := state.ReadRoots(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := archive.BindRoots(root1, root2); err != nil {
		t.Fatal(err)
	}
	want := core.Fingerprint(sha256.Sum256([]byte("identical new contents")))
	for side := 1; side <= 2; side++ {
		entries, err := archive.Load(side)
		if err != nil {
			t.Fatal(err)
		}
		entry := entries["NAME"]
		if entry == nil || entry.Fp != want || entries["name"] != nil {
			t.Fatalf("side %d: stale rename refresh overwrote reconciled version: %+v", side, entries)
		}
	}
}
