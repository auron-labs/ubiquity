package replica

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type interruptedPartialReader struct{ done bool }

func (r *interruptedPartialReader) Read(b []byte) (int, error) {
	if r.done {
		return 0, errors.New("interrupted input")
	}
	r.done = true
	return copy(b, "prefix"), nil
}

func TestPartialRetainsInterruptedPrefix(t *testing.T) {
	local := &Local{RootPath: t.TempDir()}
	dst := local.Abs("f")
	path := PartialName(local, dst)
	err := local.WritePartial(dst, 0, &interruptedPartialReader{})
	if err == nil {
		t.Fatal("interruption was ignored")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "prefix" {
		t.Fatalf("partial lost: %q %v", got, err)
	}
	if err := local.WritePartial(dst, 5, strings.NewReader("wrong offset")); err == nil {
		t.Fatal("concurrently changed prefix length accepted")
	}
	if err := local.WritePartial(dst, 6, strings.NewReader("suffix")); err != nil {
		t.Fatal(err)
	}
	r, err := local.ReadFileAt(path, 6)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	data, err := io.ReadAll(r)
	if err != nil || string(data) != "suffix" {
		t.Fatalf("resumed bytes %q %v", data, err)
	}
}

func TestPartialRefusesSymlinks(t *testing.T) {
	local := &Local{RootPath: t.TempDir()}
	victim := local.Abs("victim")
	if err := os.WriteFile(victim, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	dst := local.Abs("f")
	if err := os.Symlink(victim, PartialName(local, dst)); err != nil {
		t.Fatal(err)
	}
	for _, offset := range []int64{-1, 0, 8} {
		if err := local.WritePartial(dst, offset, strings.NewReader("corrupt")); err == nil {
			t.Errorf("symlink partial accepted at offset %d", offset)
		}
	}
	got, err := os.ReadFile(filepath.Join(local.RootPath, "victim"))
	if err != nil || string(got) != "original" {
		t.Fatalf("symlink target overwritten: %q %v", got, err)
	}
}

func TestPartialNamesSeparateLongBasenames(t *testing.T) {
	root := t.TempDir()
	prefix := strings.Repeat("x", 120)
	local := &Local{RootPath: root}
	first := PartialName(local, filepath.Join(root, prefix+"first"))
	second := PartialName(local, filepath.Join(root, prefix+"second"))
	if first == second || len(filepath.Base(first)) > 255 || !strings.Contains(first, tempInfix(local)) {
		t.Fatalf("partial names collide or exceed filesystem limits: %q %q", first, second)
	}
}
