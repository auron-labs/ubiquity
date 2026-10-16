// Package prop executes reconciliation actions on local replicas:
// copy (via rsync to a temp file + rename), mkdir, symlink, delete,
// setprops — mirroring files.ml/transport.ml and os.ml temp/rename
// conventions. Remote replicas are handled by the session layer via the
// server mode (same code, over SSH).
package prop

import (
	"fmt"
	"hash/fnv"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/scan"
)

// Options are the resolved preferences propagation depends on.
type Options struct {
	PS        scan.PropsSync
	DontChmod bool
	Rsync     bool   // use rsync executable for file data
	RsyncCmd  string // base rsync command ("rsync" or copyprog value)
	RsyncArgs []string
	MaxErrors int
}

// Env binds one replica's local root to its scan snapshot.
type Env struct {
	Root string
	Snap map[string]*scan.Info
}

// Result of one propagated item.
type Result struct {
	Path    string
	OK      bool
	Skipped bool   // conflict/problem — not attempted
	Err     error
	// Archive rows to write after success (per replica).
	Entries map[int]*core.Props // replica -> props actually present post-sync
}

// tempName mirrors Os.tempPath: ".unison.<name>[.<hash>].unison.tmp" in
// the same directory (name truncated; hash disambiguates long names).
func tempName(abs string) string {
	dir := filepath.Dir(abs)
	name := filepath.Base(abs)
	h := fnv.New64a()
	h.Write([]byte(abs))
	if len(name) > 120 {
		name = name[:120]
	}
	return filepath.Join(dir, fmt.Sprintf(".unison.%s.%x.unison.tmp", name, h.Sum64()))
}

// applyProps sets synced metadata on abs from src props
// (Fileinfo.set / Props.set with diff semantics: only synced bits).
// dstCur is the destination's current props (for mask-merging);
// pass dstCur.Perm=0 for new files.
func applyProps(abs string, src, dstCur core.Props, o *Options) error {
	mask := o.PS.PermMask
	if !o.DontChmod && mask != 0 {
		newPerm := (src.Perm & mask) | (dstCur.Perm & ^mask)
		if err := os.Chmod(abs, os.FileMode(newPerm&0o7777)); err != nil {
			return fmt.Errorf("chmod %s: %w", abs, err)
		}
	}
	if o.PS.Owner && src.Uid >= 0 {
		gid := -1
		if o.PS.Group {
			gid = src.Gid
		}
		if err := os.Chown(abs, src.Uid, gid); err != nil {
			return fmt.Errorf("chown %s: %w", abs, err)
		}
	} else if o.PS.Group && src.Gid >= 0 {
		if err := os.Chown(abs, -1, src.Gid); err != nil {
			return fmt.Errorf("chgrp %s: %w", abs, err)
		}
	}
	if o.PS.Times {
		mt := time.Unix(0, src.Mtime)
		if err := os.Chtimes(abs, time.Now(), mt); err != nil {
			return fmt.Errorf("utimes %s: %w", abs, err)
		}
	}
	return nil
}

// expectedDst re-stats the destination before committing a rename or
// delete (files.ml checkNoUpdates). want is what the destination was
// expected to look like from the scan (nil = expected absent).
// Returns the destination's *current* props on success.
func checkNoUpdates(dst string, want *scan.Info) (*scan.Info, error) {
	cur, err := os.Lstat(dst)
	if want == nil {
		if os.IsNotExist(err) {
			return &scan.Info{Typ: core.Absent}, nil
		}
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("the file %s has appeared during synchronization", dst)
	}
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("the file %s has been deleted during synchronization", dst)
		}
		return nil, err
	}
	curInfo, err2 := scanLstat(dst)
	if err2 != nil {
		return nil, err2
	}
	if curInfo.Typ != want.Typ || curInfo.Desc.Mtime != want.Desc.Mtime ||
		curInfo.Desc.Size != want.Desc.Size || curInfo.Desc.Inode != want.Desc.Inode ||
		curInfo.Link != want.Link {
		return nil, fmt.Errorf("the file %s has been modified during synchronization", dst)
	}
	_ = cur
	return curInfo, nil
}

// scanLstat re-stats with permissive defaults (all attrs recorded).
func scanLstat(abs string) (*scan.Info, error) {
	opt := &scan.Options{SyncOwner: true, SyncGroup: true}
	return scan.StatFor(abs, opt)
}

// CopyFile copies src->dst atomically: rsync into a temp file in the
// destination directory, apply synced props, then rename.
func CopyFile(srcAbs, dstAbs string, srcInfo *scan.Info, o *Options, dstExpected *scan.Info) (*scan.Info, error) {
	tmp := tempName(dstAbs)
	defer os.Remove(tmp)
	if o.Rsync {
		args := append(append([]string{}, o.RsyncArgs...), srcAbs, tmp)
		cmd := exec.Command(o.RsyncCmd, args...)
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("rsync: %s: %w", strings.TrimSpace(string(out)), err)
		}
	} else {
		if err := copyData(srcAbs, tmp); err != nil {
			return nil, err
		}
	}
	tmpInfo, err := scanLstat(tmp)
	if err != nil {
		return nil, err
	}
	if err := applyProps(tmp, srcInfo.Desc, tmpInfo.Desc, o); err != nil { //nolint:ineffassign
		return nil, err
	}
	// Re-verify destination before replacing it.
	if _, err := checkNoUpdates(dstAbs, dstExpected); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, dstAbs); err != nil {
		return nil, fmt.Errorf("rename over %s: %w", dstAbs, err)
	}
	// The archive entry records the destination's actual post-sync
	// state; applyProps already forced synced fields to the source's
	// values, so a fresh stat is the truth.
	return scanLstat(dstAbs)
}

func copyData(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o666)
	if err != nil {
		return err
	}
	_, err = out.ReadFrom(in)
	cerr := out.Close()
	if err != nil {
		return err
	}
	return cerr
}

// MkDir creates dst directory (recursively as needed) and applies props.
func MkDir(dstAbs string, srcInfo *scan.Info, o *Options) (*scan.Info, error) {
	if err := os.MkdirAll(dstAbs, 0o777); err != nil {
		return nil, err
	}
	cur, err := scanLstat(dstAbs)
	if err != nil {
		return nil, err
	}
	dstCur := core.Props{Perm: cur.Desc.Perm, Uid: cur.Desc.Uid, Gid: cur.Desc.Gid,
		Mtime: cur.Desc.Mtime, Ctime: cur.Desc.Ctime}
	if err := applyProps(dstAbs, srcInfo.Desc, dstCur, o); err != nil {
		return nil, err
	}
	post, err := scanLstat(dstAbs)
	if err != nil {
		return nil, err
	}
	res := *post
	if o.PS.Owner {
		res.Desc.Uid = srcInfo.Desc.Uid
	}
	if o.PS.Group {
		res.Desc.Gid = srcInfo.Desc.Gid
	}
	return &res, nil
}

// MkSymlink creates symlink dstAbs -> target atomically.
func MkSymlink(dstAbs, target string, o *Options, dstExpected *scan.Info) (*scan.Info, error) {
	tmp := tempName(dstAbs)
	os.Remove(tmp)
	if err := os.Symlink(target, tmp); err != nil {
		return nil, fmt.Errorf("symlink %s: %w", dstAbs, err)
	}
	if _, err := checkNoUpdates(dstAbs, dstExpected); err != nil {
		os.Remove(tmp)
		return nil, err
	}
	os.Remove(dstAbs)
	if err := os.Rename(tmp, dstAbs); err != nil {
		os.Remove(tmp)
		return nil, err
	}
	return &scan.Info{Typ: core.Symlink, Link: target}, nil
}

// Delete removes dstAbs (files/symlinks unlink; dirs recursively),
// mirroring Os.delete incl. unwritable-directory chmod handling.
func Delete(dstAbs string, o *Options, dstExpected *scan.Info) error {
	if _, err := checkNoUpdates(dstAbs, dstExpected); err != nil {
		return err
	}
	return removeAll(dstAbs)
}

func removeAll(abs string) error {
	fi, err := os.Lstat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if fi.IsDir() {
		ents, err := os.ReadDir(abs)
		if err != nil {
			return err
		}
		for _, e := range ents {
			if err := removeAll(filepath.Join(abs, e.Name())); err != nil {
				return err
			}
		}
		if err := os.Remove(abs); err != nil {
			// Unison chmods unwritable dirs before retry (os.ml).
			os.Chmod(abs, 0o700)
			return os.Remove(abs)
		}
		return nil
	}
	err = os.Remove(abs)
	if err != nil && fi.Mode()&0o200 == 0 {
		os.Chmod(abs, 0o600)
		err = os.Remove(abs)
	}
	return err
}

// SetProps applies synced props on an unchanged-content path.
func SetProps(dstAbs string, src core.Props, o *Options) (*scan.Info, error) {
	cur, err := scanLstat(dstAbs)
	if err != nil {
		return nil, err
	}
	if err := applyProps(dstAbs, src, cur.Desc, o); err != nil {
		return nil, err
	}
	return scanLstat(dstAbs)
}

// TempCleanup removes stale .unison.*.unison.tmp files older than
// 30 days under root (os.ml:125-155 behavior during scans).
func TempCleanup(root string) {
	filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil
		}
		n := info.Name()
		if !info.IsDir() && strings.HasPrefix(n, ".unison.") &&
			strings.HasSuffix(n, ".unison.tmp") &&
			time.Since(info.ModTime()) > 30*24*time.Hour {
			os.Remove(p)
		}
		return nil
	})
}

// syscallStat is exposed for archive building.
var _ = syscall.Stat_t{}
