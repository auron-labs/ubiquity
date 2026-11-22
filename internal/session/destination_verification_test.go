package session

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDestinationChangesAfterScanArePreserved(t *testing.T) {
	for _, kind := range []string{"file", "descendant"} {
		t.Run(kind, func(t *testing.T) {
			a, b, st := setup(t)
			name := "f"
			if kind == "descendant" {
				name = "d/f"
			}
			writeFile(t, filepath.Join(a, name), "before")
			writeFile(t, filepath.Join(a, "keep"), "keep")
			if code, out := runSync(t, a, b, st, nil); code != 0 {
				t.Fatalf("seed %d: %s", code, out)
			}
			if kind == "file" {
				writeFile(t, filepath.Join(a, name), "source")
			} else {
				os.RemoveAll(filepath.Join(a, "d"))
			}
			s, at, bt, sa, sb, arch, items := preparePropagation(t, a, b, st)
			defer arch.Close()
			info, err := os.Stat(filepath.Join(b, name))
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(b, name), "edited")
			if err := os.Chtimes(filepath.Join(b, name), time.Now(), info.ModTime()); err != nil {
				t.Fatal(err)
			}
			if len(items) != 1 {
				t.Fatalf("items: %+v", items)
			}
			result := propagateItem(context.Background(), s, at, bt, items[0], sa, sb, arch)
			if result.Err == nil {
				t.Fatal("concurrent destination edit was accepted")
			}
			if got := readFile(t, filepath.Join(b, name)); got != "edited" {
				t.Fatalf("independent edit destroyed: %q", got)
			}
		})
	}
}
