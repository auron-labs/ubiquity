package replica

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// Flush writes everything changed at the given root-relative paths to disk,
// with one flush for each filesystem that holds any of them.
func (l *Local) Flush(paths []string) error {
	if _, err := os.Stat(l.RootPath); err != nil {
		// Without its root the replica may have been unmounted, not deleted.
		return err
	}
	flushed := map[uint64]bool{}
	flush := func(abs string) error {
		st, err := os.Stat(abs)
		for err != nil && abs != l.RootPath {
			// Removed since, or a dangling link: its nearest parent will do.
			abs = filepath.Dir(abs)
			st, err = os.Stat(abs)
		}
		if err != nil {
			return err
		}
		device := uint64(st.Sys().(*syscall.Stat_t).Dev) //nolint:unconvert // Dev's type differs across GOOS
		if flushed[device] {
			return nil
		}
		if !st.IsDir() {
			// A followed link's target can be on another filesystem.
			if abs, err = filepath.EvalSymlinks(abs); err != nil {
				return err
			}
			abs = filepath.Dir(abs)
		}
		if err := flushFilesystem(abs); err != nil {
			return fmt.Errorf("flushing the filesystem of %s: %w", abs, err)
		}
		flushed[device] = true
		return nil
	}
	parents := map[string]bool{}
	for _, p := range paths {
		abs := l.Abs(p)
		if parent := filepath.Dir(abs); p != "" && !parents[parent] {
			parents[parent] = true
			if err := flush(parent); err != nil {
				return err
			}
		}
		if err := flush(abs); err != nil {
			return err
		}
	}
	return nil
}

func (l *Local) BootID() string { return bootID() }

func (s *SSH) Flush(paths []string) error {
	_, err := s.rpc(&WireRequest{Op: OpFlush, Subpaths: paths})
	return err
}

func (s *SSH) BootID() string { return s.bootID }

// ConnectionError reports that a remote replica could not be asked, as
// opposed to an operation that failed there.
type ConnectionError struct {
	message string
	err     error
}

func (e *ConnectionError) Error() string { return e.message }
func (e *ConnectionError) Unwrap() error { return e.err }
