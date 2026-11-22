package replica

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type failedDumpReader struct{}

func (failedDumpReader) Read(p []byte) (int, error) {
	return copy(p, "partial"), io.ErrUnexpectedEOF
}

func TestLocalArchiveDumpIsPrivateAndAtomic(t *testing.T) {
	dir := t.TempDir()
	name := "ar" + strings.Repeat("a", 32) + ".unison.dump"
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("old complete dump"), 0o600); err != nil {
		t.Fatal(err)
	}
	local := &Local{RootPath: t.TempDir()}
	if err := local.DumpArchive(dir, name, failedDumpReader{}); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("source read failure lost: %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "old complete dump" {
		t.Fatalf("failed export replaced the old dump: %q %v", data, err)
	}
	victim := filepath.Join(dir, "victim")
	if err := os.WriteFile(victim, []byte("valuable"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, path); err != nil {
		t.Fatal(err)
	}
	if err := local.DumpArchive(dir, name, strings.NewReader("new dump")); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(victim); err != nil || string(data) != "valuable" {
		t.Fatalf("export followed the dump symlink: %q %v", data, err)
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 {
		t.Fatalf("dump is not a private regular file: %v %v", info, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatalf("temporary export files survived: %v %v", entries, err)
	}
}

func TestArchiveDumpRejectsOtherNames(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"../profile.pkl", "/tmp/profile.pkl", "default.pkl", "ar" + strings.Repeat("A", 32) + ".unison.dump", "ar1.unison.dump"} {
		if err := (&Local{}).DumpArchive(dir, name, strings.NewReader("data")); err == nil {
			t.Errorf("accepted arbitrary dump name %q", name)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("invalid names changed the state directory: %v %v", entries, err)
	}
}

func TestArchiveDumpHonorsReadOnlyDestination(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("write permission failure requires an unprivileged user")
	}
	dir := t.TempDir()
	name := "ar" + strings.Repeat("e", 32) + ".unison.dump"
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("protected"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := (&Local{}).DumpArchive(dir, name, strings.NewReader("replacement")); !os.IsPermission(err) {
		t.Fatalf("read-only dump was replaced: %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "protected" {
		t.Fatalf("protected dump changed: %q %v", data, err)
	}
}
