package session

import (
	"os"
	"path/filepath"
	"sort"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/pred"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
)

// files.ml stashes current versions only once their synchronization succeeds.
func stashCurrent(s *Settings, target replica.Target, abs, path string) error {
	if !pred.Ignored(s.BackupCurrent, s.BackupCurrentNot, path) {
		return nil
	}
	opt := scan.Options{}
	if s.Prop.Scan != nil {
		opt = *s.Prop.Scan
	}
	opt.TrackRoot, opt.AllowMissingRoot, opt.PathPrefix = true, true, path
	infos, errs, err := target.TreeAt(abs, &opt)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, err := range errs {
		return err
	}
	paths := make([]string, 0, len(infos))
	for p := range infos {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		info := infos[p]
		logical := filepath.ToSlash(filepath.Join(path, p))
		if logical == "." {
			logical = ""
		}
		if info.Typ == core.Dir || !pred.Ignored(s.BackupCurrent, s.BackupCurrentNot, logical) {
			continue
		}
		physical := filepath.Join(abs, p)
		if info.ResolvedPath != "" {
			physical = info.ResolvedPath
		}
		if err := target.Backup(target.Abs(""), logical, physical, s.BackupOptions); err != nil {
			return err
		}
	}
	return nil
}
