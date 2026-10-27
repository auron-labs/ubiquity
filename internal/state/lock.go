package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/sys/unix"
)

type LockedError struct{ Path string }

func (e *LockedError) Error() string {
	return fmt.Sprintf("Warning: the archives are locked. If no other instance is running, remove %s or use -ignorelocks", e.Path)
}

func IsLocked(err error) bool {
	var locked *LockedError
	return errors.As(err, &locked)
}

// Canonical history aliases must share the legacy database's checkpoint lock.
func archiveLockTarget(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err == nil {
		return resolved, nil
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	if _, statErr := os.Lstat(absolute); !os.IsNotExist(statErr) {
		if statErr != nil {
			return "", statErr
		}
		return "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(absolute))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, filepath.Base(absolute)), nil
}

// Hard-link an exclusive temporary inode, as Source lock.ml does on Unix.
func acquireArchiveLock(archive string, ignore bool) (func(), error) {
	path := archive + ".lock"
	file, err := os.CreateTemp(filepath.Dir(archive), ".archive-lock-")
	if err != nil {
		return nil, err
	}
	tmp := file.Name()
	defer os.Remove(tmp)
	info, statErr := file.Stat()
	if statErr != nil {
		file.Close()
		return nil, statErr
	}
	if err := os.Link(tmp, path); err != nil {
		file.Close()
		if os.IsExist(err) {
			if ignore {
				fd, err := unix.Open(path, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
				if err != nil {
					return nil, err
				}
				held := os.NewFile(uintptr(fd), path)
				previous, err := held.Stat()
				if err != nil {
					held.Close()
					return nil, err
				}
				return releaseArchiveLock(path, previous, held), nil
			}
			return nil, &LockedError{Path: path}
		}
		return nil, err
	}
	return releaseArchiveLock(path, info, file), nil
}

func releaseArchiveLock(path string, info os.FileInfo, held *os.File) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			defer held.Close()
			// A manually replaced lock belongs to its new owner.
			if current, err := os.Lstat(path); err == nil && os.SameFile(info, current) {
				unix.Unlink(path)
			}
		})
	}
}
