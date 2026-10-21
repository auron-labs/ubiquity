package prop

import (
	"fmt"
	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"os"
)

// Verify checks an approved snapshot immediately before a destructive action.
func Verify(target replica.Target, abs, path string, expected *scan.Info, scanOpt *scan.Options) error {
	approved := scan.Options{}
	if scanOpt != nil {
		approved = *scanOpt
	}
	approved.PathPrefix = path
	_, err := checkNoUpdates(target, abs, expected, &approved)
	return err
}

// CommitReplacement installs a complete staged object. Incompatible types
// make room by rename, retaining the old object until installation succeeds.
func CommitReplacement(dst replica.Target, tmp, abs string, expected *scan.Info) error {
	if _, err := checkNoUpdates(dst, abs, expected, nil); err != nil {
		return err
	}
	staged, err := dst.Lstat(tmp)
	if err != nil {
		return err
	}
	if expected == nil || expected.Typ != core.Dir && staged.Typ != core.Dir {
		return dst.Rename(tmp, abs)
	}
	backup := replica.TempName(dst.Canon(), abs)
	if err := dst.Rename(abs, backup); err != nil {
		return err
	}
	if err := dst.Rename(tmp, abs); err != nil {
		if _, statErr := dst.Lstat(abs); os.IsNotExist(statErr) {
			if restoreErr := dst.Rename(backup, abs); restoreErr == nil {
				return fmt.Errorf("installing replacement %s: %w (original restored)", abs, err)
			}
		}
		return fmt.Errorf("installing replacement %s: %w; original retained at %s", abs, err, backup)
	}
	if err := dst.RemoveAll(backup); err != nil {
		return fmt.Errorf("replacement installed; cleaning previous destination %s: %w", backup, err)
	}
	return nil
}
