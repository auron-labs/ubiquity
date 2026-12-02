package session

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/replica"
)

func createKind(t *testing.T, root, kind string) {
	t.Helper()
	p := filepath.Join(root, "item")
	switch kind {
	case "file":
		writeFile(t, p, "replacement file")
	case "dir":
		writeFile(t, filepath.Join(p, "child"), "replacement child")
	case "link":
		if err := os.Symlink("keep", p); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTypeReplacementsPropagateAndRemainStable(t *testing.T) {
	for _, from := range []string{"file", "dir", "link"} {
		for _, to := range []string{"file", "dir", "link"} {
			if from == to {
				continue
			}
			t.Run(from+"-to-"+to, func(t *testing.T) {
				a, b, st := setup(t)
				writeFile(t, filepath.Join(a, "keep"), "keep")
				createKind(t, a, from)
				if code, out := runSync(t, a, b, st, nil); code != 0 {
					t.Fatalf("seed %d: %s", code, out)
				}
				os.RemoveAll(filepath.Join(a, "item"))
				createKind(t, a, to)
				if code, out := runSync(t, a, b, st, nil); code != 0 {
					t.Fatalf("replacement %d: %s", code, out)
				}
				switch to {
				case "file":
					if readFile(t, filepath.Join(b, "item")) != "replacement file" {
						t.Fatal("wrong file")
					}
				case "dir":
					if readFile(t, filepath.Join(b, "item/child")) != "replacement child" {
						t.Fatal("wrong child")
					}
				case "link":
					if target, err := os.Readlink(filepath.Join(b, "item")); err != nil || target != "keep" {
						t.Fatalf("wrong link %q %v", target, err)
					}
				}
				if code, out := runSync(t, a, b, st, map[string]string{"fastcheck": "false"}); code != 0 {
					t.Fatalf("repeat %d: %s", code, out)
				}
			})
		}
	}
}

type failStagedCopy struct{ *replica.Local }

func (t *failStagedCopy) ReadFileAt(string, int64) (io.ReadCloser, error) {
	return nil, errors.New("injected transfer failure")
}

func TestFailedDirectoryReplacementPreservesOldDestination(t *testing.T) {
	a, b, st := setup(t)
	writeFile(t, filepath.Join(a, "item"), "original file")
	writeFile(t, filepath.Join(a, "keep"), "keep")
	if code, out := runSync(t, a, b, st, nil); code != 0 {
		t.Fatal(code, out)
	}
	os.Remove(filepath.Join(a, "item"))
	writeFile(t, filepath.Join(a, "item/child"), "new child")
	s, at, bt, sa, sb, arch, items := preparePropagation(t, a, b, st)
	defer arch.Close()
	if len(items) != 1 {
		t.Fatal(items)
	}
	result := propagateItem(context.Background(), s, &failStagedCopy{at}, bt, items[0], sa, sb, arch)
	if result.Err == nil {
		t.Fatal("injected failure succeeded")
	}
	if got := readFile(t, filepath.Join(b, "item")); got != "original file" {
		t.Fatalf("failed copy destroyed old destination: %q", got)
	}
}
