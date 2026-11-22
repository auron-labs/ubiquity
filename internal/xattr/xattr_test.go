package xattr

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestAttributeSelectionAndBinaryRoundTrip(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src"), filepath.Join(root, "dst")
	for _, p := range []string{src, dst} {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	set := func(p, n string, v []byte) {
		t.Helper()
		if err := unix.Setxattr(p, n, v, 0); err != nil {
			t.Fatal(err)
		}
	}
	set(src, "user.keep", []byte{0, 255, 128, 1})
	set(src, "user.empty", []byte{})
	set(src, "user.\xff", []byte("raw name"))
	set(src, "user.drop", []byte("excluded source"))
	set(dst, "user.drop", []byte("keep destination"))
	set(dst, "user.obsolete", []byte("remove"))
	o, err := Compile(Specs{Enabled: true, Ignore: []string{"Path drop"}})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := Read(src, o)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(dst, encoded, o); err != nil {
		t.Fatal(err)
	}
	got, err := Read(dst, o)
	if err != nil || got != encoded {
		t.Fatalf("round trip: %q != %q (%v)", got, encoded, err)
	}
	buf := make([]byte, 50)
	n, err := unix.Getxattr(dst, "user.drop", buf)
	if err != nil || string(buf[:n]) != "keep destination" {
		t.Fatalf("ignored attribute changed: %q %v", buf[:n], err)
	}
	if _, err := unix.Getxattr(dst, "user.obsolete", nil); err == nil {
		t.Fatal("retained selected attribute absent at source")
	}
	o, err = Compile(Specs{Enabled: true, Ignore: []string{"Path *"}, IgnoreNot: []string{"Path keep"}})
	if err != nil {
		t.Fatal(err)
	}
	filtered, err := Read(src, o)
	if err != nil {
		t.Fatal(err)
	}
	if filtered == encoded || filtered == "[]" {
		t.Fatal("override did not select only keep")
	}
	if v, err := Read(filepath.Join(root, "missing"), Options{}); err != nil || v != "" {
		t.Fatal("disabled attributes accessed filesystem", err)
	}
}

func TestNamespaceFilters(t *testing.T) {
	o, err := Compile(Specs{Enabled: true, Ignore: []string{"Regex !(security|trusted)[.].*", "Path !system.posix_acl_*"}, IgnoreNot: []string{"Path !security.selinux"}})
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"user.keep": true, "security.selinux": true, "security.other": false, "trusted.foo": false, "system.posix_acl_access": false} {
		if o.selected(exposedName(name)) != want {
			t.Errorf("namespace selection: %s", name)
		}
	}
}
