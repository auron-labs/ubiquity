package replica

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/aaronflorey/unison-rs/internal/scan"
	"golang.org/x/sys/unix"
)

// BackupOptions carries naming and retention settings to the filesystem's host.
type BackupOptions struct {
	Location, Directory, Prefix, Suffix string
	Max                                 int
}

func (l *Local) CentralBackupDirectory(o BackupOptions) (string, error) {
	o.Location = "central"
	dir, _, err := backupLocation("", "", o)
	if err != nil {
		return "", err
	}
	return CanonicalRootPath(dir)
}

// Backup copies an approved object without removing the live destination.
// The caller must verify it again before performing a destructive operation.
func (l *Local) Backup(root, path, abs string, o BackupOptions) error {
	st, err := os.Lstat(abs)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	dir, path, err := backupLocation(root, path, o)
	if err != nil {
		return err
	}
	name := func(p string, version int) string { return backupName(dir, p, version, o) }
	var rotate func(string, int) error
	rotate = func(p string, version int) error {
		n := name(p, version)
		if _, e := os.Lstat(n); os.IsNotExist(e) {
			return nil
		} else if e != nil {
			return e
		}
		if version >= o.Max {
			return l.RemoveAll(n)
		}
		if e := rotate(p, version+1); e != nil {
			return e
		}
		return os.Rename(n, name(p, version+1))
	}
	var parents func(string) error
	parents = func(p string) error {
		if p == "." || p == "" {
			return os.MkdirAll(dir, 0o777)
		}
		if e := parents(filepath.Dir(p)); e != nil {
			return e
		}
		n := filepath.Join(dir, p)
		if fi, e := os.Lstat(n); e == nil {
			if fi.IsDir() {
				return nil
			}
			if e := rotate(p, 0); e != nil {
				return e
			}
		} else if !os.IsNotExist(e) {
			return e
		}
		fi, err := os.Stat(dir)
		if err != nil {
			return err
		}
		return os.Mkdir(n, fi.Mode().Perm())
	}
	dst := name(path, 0)
	if old, e := os.Lstat(dst); e == nil && old.Mode().Type() == st.Mode().Type() {
		if st.Mode().IsRegular() {
			a, e := scan.Fingerprint(abs)
			if e != nil {
				return e
			}
			b, e := scan.Fingerprint(dst)
			if e != nil {
				return e
			}
			if a == b {
				return nil
			}
		} else if st.Mode()&os.ModeSymlink != 0 {
			a, e := os.Readlink(abs)
			if e != nil {
				return e
			}
			b, e := os.Readlink(dst)
			if e != nil {
				return e
			}
			if a == b {
				return nil
			}
		}
	}
	if o.Location == "central" {
		if err := parents(filepath.Dir(path)); err != nil {
			return err
		}
	}
	if err := rotate(path, 0); err != nil {
		return err
	}
	base, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), base.Mode().Perm()); err != nil {
		return err
	}
	return copyBackup(abs, dst)
}

func backupLocation(root, path string, o BackupOptions) (string, string, error) {
	dir := root
	if path == "" {
		path = filepath.Base(root)
		dir = filepath.Dir(root)
	}
	if o.Location == "central" {
		for _, name := range []string{"UNISONBACKUPDIR", "UNISONMIRRORDIR"} {
			if value, ok := os.LookupEnv(name); ok {
				dir, err := filepath.Abs(value)
				return dir, path, err
			}
		}
		dir = o.Directory
		if dir == "" {
			var exists bool
			dir, exists = os.LookupEnv("UNISON")
			if !exists {
				home, e := os.UserHomeDir()
				if e != nil {
					return "", "", e
				}
				dir = filepath.Join(home, ".unison")
			}
			dir = filepath.Join(dir, "backup")
		}
	}
	return dir, path, nil
}

func backupName(dir, path string, version int, o BackupOptions) string {
	if version == 0 && o.Location == "central" {
		return filepath.Join(dir, path)
	}
	replace := func(s string) string { return strings.ReplaceAll(s, "$VERSION", strconv.Itoa(version)) }
	return filepath.Join(dir, filepath.Dir(path), replace(o.Prefix)+filepath.Base(path)+replace(o.Suffix))
}

// BackupPath resolves a retained version on this host, including environment overrides.
func BackupPath(root, path string, version int, o BackupOptions) (string, error) {
	dir, path, err := backupLocation(root, path, o)
	if err != nil {
		return "", err
	}
	return backupName(dir, path, version, o), nil
}

func copyBackup(src, dst string) (err error) {
	created := false
	defer func() {
		if err != nil && created {
			_ = (&Local{}).RemoveAll(dst)
		}
	}()
	st, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if err := os.Symlink(target, dst); err != nil {
			return err
		}
		created = true
		return copyBackupXattrs(src, dst)
	}
	if st.IsDir() {
		if err := os.Mkdir(dst, 0o700); err != nil {
			return err
		}
		created = true
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := copyBackup(filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name())); err != nil {
				return err
			}
		}
	} else {
		if !st.Mode().IsRegular() {
			return fmt.Errorf("unsupported backup type: %s", src)
		}
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		created = true
		_, err = io.Copy(out, in)
		if err == nil {
			err = out.Sync()
		}
		closeErr := out.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	if err := os.Chmod(dst, st.Mode()); err != nil {
		return err
	}
	if err := copyBackupXattrs(src, dst); err != nil {
		return err
	}
	return os.Chtimes(dst, st.ModTime(), st.ModTime())
}

func copyBackupXattrs(src, dst string) error {
	size, err := unix.Llistxattr(src, nil)
	if errors.Is(err, unix.ENOTSUP) {
		return nil // Filesystems without xattrs have no attributes to preserve.
	}
	if err != nil {
		return errWithPath("listxattr", src, err)
	}
	if size == 0 {
		return nil
	}
	names := make([]byte, size)
	n, err := unix.Llistxattr(src, names)
	if err != nil {
		return errWithPath("listxattr", src, err)
	}
	for _, name := range strings.Split(string(names[:n]), "\x00") {
		if name == "" {
			continue
		}
		size, err := unix.Lgetxattr(src, name, nil)
		if err != nil {
			return errWithPath("getxattr", src, err)
		}
		value := make([]byte, size)
		if size > 0 {
			n, err := unix.Lgetxattr(src, name, value)
			if err != nil {
				return errWithPath("getxattr", src, err)
			}
			value = value[:n]
		}
		if err := unix.Lsetxattr(dst, name, value, 0); err != nil {
			return errWithPath("setxattr", dst, err)
		}
	}
	return nil
}
