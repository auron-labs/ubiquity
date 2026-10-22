package replica

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestBackupCopyFailureCleansPartial(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "backup")
	listener, err := net.Listen("unix", filepath.Join(src, "socket"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if err := os.WriteFile(filepath.Join(src, "a"), []byte("saved"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := copyBackup(src, dst); err == nil {
		t.Fatal("expected unsupported socket failure")
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatalf("partial backup survived: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(src, "a")); err != nil || string(data) != "saved" {
		t.Fatalf("live file lost: %q %v", data, err)
	}
}

func TestBackupRetentionAndDuplicate(t *testing.T) {
	for _, location := range []string{"local", "central"} {
		t.Run(location, func(t *testing.T) {
			root, central := t.TempDir(), t.TempDir()
			t.Setenv("UNISONBACKUPDIR", central)
			local := &Local{RootPath: root}
			o := BackupOptions{Location: location, Prefix: ".bak.$VERSION.", Max: 1}
			for _, data := range []string{"a", "b", "b", "c"} {
				if err := os.WriteFile(local.Abs("f"), []byte(data), 0o640); err != nil {
					t.Fatal(err)
				}
				if err := local.Backup(root, "f", local.Abs("f"), o); err != nil {
					t.Fatal(err)
				}
			}
			dir, current := root, ".bak.0.f"
			if location == "central" {
				dir, current = central, "f"
			}
			for name, want := range map[string]string{current: "c", ".bak.1.f": "b"} {
				data, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil || string(data) != want {
					t.Fatalf("%s: %q, %v", name, data, err)
				}
			}
			if _, err := os.Lstat(filepath.Join(dir, ".bak.2.f")); !os.IsNotExist(err) {
				t.Fatalf("retention limit: %v", err)
			}
			data, err := os.ReadFile(local.Abs("f"))
			if err != nil || string(data) != "c" {
				t.Fatalf("live data changed: %q, %v", data, err)
			}
		})
	}
}

func TestBackupCentralParentChangesType(t *testing.T) {
	root, central := t.TempDir(), t.TempDir()
	t.Setenv("UNISONBACKUPDIR", central)
	l := &Local{RootPath: root}
	o := BackupOptions{Location: "central", Prefix: ".bak.$VERSION.", Max: 2}
	if err := os.WriteFile(l.Abs("x"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := l.Backup(root, "x", l.Abs("x"), o); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(l.Abs("x")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(l.Abs("x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", l.Abs("x/link")); err != nil {
		t.Fatal(err)
	}
	if err := l.Backup(root, "x/link", l.Abs("x/link"), o); err != nil {
		t.Fatal(err)
	}
	if target, err := os.Readlink(filepath.Join(central, "x/link")); err != nil || target != "missing" {
		t.Fatalf("symlink: %q %v", target, err)
	}
	if data, err := os.ReadFile(filepath.Join(central, ".bak.1.x")); err != nil || string(data) != "old" {
		t.Fatalf("old parent: %q %v", data, err)
	}
}

func TestBackupFailureLeavesLiveFile(t *testing.T) {
	root := t.TempDir()
	l := &Local{RootPath: root}
	if err := os.WriteFile(l.Abs("f"), []byte("important"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("UNISONBACKUPDIR", l.Abs("f/blocked"))
	if err := l.Backup(root, "f", l.Abs("f"), BackupOptions{Location: "central", Prefix: ".bak.$VERSION.", Max: 2}); err == nil {
		t.Fatal("expected backup failure")
	}
	if data, err := os.ReadFile(l.Abs("f")); err != nil || string(data) != "important" {
		t.Fatalf("live data lost: %q %v", data, err)
	}
}
