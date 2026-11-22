package replica

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCanonicalRootPreservesPhysicalTraversal(t *testing.T) {
	base := t.TempDir()
	inside := filepath.Join(base, "else", "inside")
	if err := os.MkdirAll(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("else/inside", filepath.Join(base, "link")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ suffix, want string }{
		{"link", inside},
		{"link/new", filepath.Join(inside, "new")},
		{"link/new/", filepath.Join(inside, "new")},
		{"link/../new", filepath.Join(base, "else", "new")},
	} {
		// Do not use filepath.Join: cleaning link/.. before resolution is the
		// behavior this regression must detect.
		got, err := CanonicalRootPath(base + "/" + tc.suffix)
		if err != nil || got != tc.want {
			t.Errorf("canonicalize %q = %q, want %q: %v", tc.suffix, got, tc.want, err)
		}
	}
	if _, err := CanonicalRootPath(base + "/link/no-parent/new"); err == nil {
		t.Fatal("missing intermediate parent was accepted")
	}
	file := filepath.Join(inside, "file")
	if err := os.WriteFile(file, []byte("f"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "file-link")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	if got, err := CanonicalRootPath(link); err != nil || got != link {
		t.Fatalf("file-root basename was dereferenced: %q %v", got, err)
	}
}

func TestCanonicalRootRequiresAccessibleParent(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("search permission failure requires an unprivileged user")
	}
	base := t.TempDir()
	denied := filepath.Join(base, "denied")
	if err := os.Mkdir(denied, 0o000); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(denied, 0o700) }()
	if got, err := CanonicalRootPath(denied); err != nil || got != denied {
		t.Fatalf("reference parent fallback for inaccessible root lost: %q %v", got, err)
	}
	if _, err := CanonicalRootPath(denied + "/child"); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("inaccessible parent did not fail: %v", err)
	}
}
