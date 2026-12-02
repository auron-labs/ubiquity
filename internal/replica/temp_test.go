package replica

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteTempRejectsPredictableSymlinkAndKeepsConcurrentCopies(t *testing.T) {
	root := t.TempDir()
	dst := filepath.Join(root, "f")
	outside := filepath.Join(t.TempDir(), "valuable")
	if err := os.WriteFile(outside, []byte("preserve"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(root, fmt.Sprintf(".unison.f%sunison.tmp", tempInfix(&Local{RootPath: root})))
	if err := os.Symlink(outside, old); err != nil {
		t.Fatal(err)
	}
	target := &Local{RootPath: root}
	one, err := target.WriteTemp(dst, strings.NewReader("one"))
	if err != nil {
		t.Fatal(err)
	}
	two, err := target.WriteTemp(dst, strings.NewReader("two"))
	if err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]string{outside: "preserve", one: "one", two: "two"} {
		data, err := os.ReadFile(p)
		if err != nil || string(data) != want {
			t.Errorf("%s = %q, %v; want %q", p, data, err, want)
		}
	}
	if one == two || one == old || two == old {
		t.Errorf("temporary paths are not exclusive: %s %s", one, two)
	}
}
