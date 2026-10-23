package replica

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestBackupPreservesXattrs(t *testing.T) {
	for _, location := range []string{"local", "central"} {
		t.Run(location, func(t *testing.T) {
			root, central := t.TempDir(), t.TempDir()
			t.Setenv("UNISONBACKUPDIR", central)
			src := filepath.Join(root, "tree")
			if err := os.Mkdir(src, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(src, "file"), []byte("saved"), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, path := range []string{src, filepath.Join(src, "file")} {
				for name, value := range map[string][]byte{"user.backup": {0, 1, 255}, "user.empty": {}} {
					if err := unix.Setxattr(path, name, value, 0); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := (&Local{}).Backup(root, "tree", src, BackupOptions{Location: location, Prefix: ".bak.$VERSION.", Max: 2}); err != nil {
				t.Fatal(err)
			}
			dst := filepath.Join(root, ".bak.0.tree")
			if location == "central" {
				dst = filepath.Join(central, "tree")
			}
			for _, path := range []string{dst, filepath.Join(dst, "file")} {
				for name, want := range map[string]string{"user.backup": "\x00\x01\xff", "user.empty": ""} {
					buf := make([]byte, 32)
					n, err := unix.Getxattr(path, name, buf)
					if err != nil {
						t.Fatalf("%s %s: %v", path, name, err)
					}
					if string(buf[:n]) != want {
						t.Fatalf("%s %s: got %q; want %q", path, name, buf[:n], want)
					}
				}
			}
		})
	}
}

func TestBackupDirectoryPermissions(t *testing.T) {
	if os.Getenv("UNISON_TEST_BACKUP_UMASK") == "" {
		// Umask is process-wide; change it only in an isolated test process.
		cmd := exec.Command(os.Args[0], "-test.run=^TestBackupDirectoryPermissions$")
		cmd.Env = append(os.Environ(), "UNISON_TEST_BACKUP_UMASK=1")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, output)
		}
		return
	}
	previous := unix.Umask(0o002)
	defer unix.Umask(previous)
	root := t.TempDir()
	if err := os.Chmod(root, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, "file")
	o := BackupOptions{Location: "local", Prefix: "back/deep/$VERSION-", Max: 2}
	for _, data := range []string{"saved", "changed"} {
		if err := os.WriteFile(src, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := (&Local{}).Backup(root, "file", src, o); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{"back", "back/deep"} {
		st, err := os.Stat(filepath.Join(root, dir))
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != 0o755 {
			t.Fatalf("%s permissions = %o, want 755", dir, st.Mode().Perm())
		}
	}
}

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
