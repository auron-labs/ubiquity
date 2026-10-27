package replica

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// StateDirectory is shared by the native client and its diagnostic endpoint.
// An explicitly empty UNISON remains empty rather than selecting a default.
func StateDirectory() string {
	if dir, ok := os.LookupEnv("UNISON"); ok {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".unison"
	}
	return filepath.Join(home, ".unison")
}

// ArchiveDumpPath only permits diagnostic filenames, never caller-chosen paths.
func ArchiveDumpPath(dir, name string) (string, error) {
	const suffix = ".unison.dump"
	if !strings.HasPrefix(name, "ar") || !strings.HasSuffix(name, suffix) || len(name) != 2+32+len(suffix) {
		return "", fmt.Errorf("invalid archive dump name %q", name)
	}
	for _, b := range name[2 : 2+32] {
		if !(b >= '0' && b <= '9' || b >= 'a' && b <= 'f') {
			return "", fmt.Errorf("invalid archive dump name %q", name)
		}
	}
	return filepath.Join(dir, name), nil
}

// CheckArchiveDumpDestination preserves ordinary write-permission failures.
// A symlink is replaced as a directory entry; its target is never opened.
func CheckArchiveDumpDestination(path string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	file, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	return file.Close()
}

// DumpArchive atomically replaces a private diagnostic file. It never follows
// an existing dump symlink or exposes partial metadata at the final name.
func (l *Local) DumpArchive(dir, name string, data io.Reader) error {
	path, err := ArchiveDumpPath(dir, name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err := CheckArchiveDumpDestination(path); err != nil {
		return err
	}
	file, err := os.OpenFile(TempName(l.Canon(), path), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err = io.Copy(file, data); err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}

func (s *SSH) DumpArchive(_ string, name string, data io.Reader) error {
	if _, err := ArchiveDumpPath("", name); err != nil {
		return err
	}
	_, err := s.writeStream("dumpArchive", name, 0, false, data)
	return err
}
