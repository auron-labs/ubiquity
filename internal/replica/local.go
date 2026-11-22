package replica

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/xattr"
)

// Local is a Target over the local filesystem. Its per-path methods are
// also the building blocks of the -server implementation: the server is
// a stateless Local target behind the JSON protocol (its RootPath is
// unused for absolute-path ops).
type Local struct {
	RootPath string // canonical absolute root ("" usable for stateless serving)
}

var statOpts = &scan.Options{SyncOwner: true, SyncGroup: true}

// Canon returns the canonical root string.
func (l *Local) Canon() string { return l.RootPath }

func (l *Local) WriteTestFile(abs string, data io.Reader) error {
	file, err := os.OpenFile(abs, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := io.Copy(file, data)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

// Abs joins a root-relative path to the absolute local path.
func (l *Local) Abs(rel string) string {
	if rel == "" {
		return l.RootPath
	}
	return filepath.Join(l.RootPath, filepath.FromSlash(rel))
}

// Tree scans the local root (scan.Tree).
func (l *Local) Tree(subpaths []string, opt *scan.Options) (map[string]*scan.Info, map[string]error, error) {
	return scan.Tree(l.RootPath, subpaths, opt)
}

// Lstat stats one absolute path (all attributes recorded).
func (l *Local) Lstat(abs string) (*scan.Info, error) {
	return scan.StatFor(abs, statOpts)
}

func (l *Local) ReadXattrs(abs string, policy xattr.Specs) (string, error) {
	o, err := xattr.Compile(policy)
	if err != nil {
		return "", err
	}
	return xattr.Read(abs, o)
}

// Fingerprint computes the SHA-256 content digest.
func (l *Local) Fingerprint(abs string) (core.Fingerprint, error) {
	return scan.Fingerprint(abs)
}

// ReadFile opens abs for reading.
func (l *Local) ReadFile(abs string) (io.ReadCloser, error) {
	return os.Open(abs)
}

// WriteTemp streams data into a fresh temp file in dstAbs's directory.
func (l *Local) WriteTemp(dstAbs string, data io.Reader) (string, error) {
	tmp := TempName(l.Canon(), dstAbs)
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return "", err
	}
	_, werr := out.ReadFrom(data)
	cerr := out.Close()
	if werr != nil {
		os.Remove(tmp)
		return "", werr
	}
	if cerr != nil {
		os.Remove(tmp)
		return "", cerr
	}
	return tmp, nil
}

// Rename atomically replaces dst with tmp.
func (l *Local) Rename(tmp, dst string) error {
	if err := os.Rename(tmp, dst); err != nil {
		return &os.PathError{Op: "rename", Path: tmp, Err: err}
	}
	return nil
}

// RemoveTmp removes a temp file; missing is not an error.
func (l *Local) RemoveTmp(tmp string) error {
	if err := os.Remove(tmp); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Mkdir creates abs recursively and returns its post-create Info.
func (l *Local) Mkdir(abs string, mode os.FileMode) (*scan.Info, error) {
	if err := os.MkdirAll(abs, mode); err != nil {
		return nil, err
	}
	return l.Lstat(abs)
}

// Symlink creates a symlink at abs pointing to target.
func (l *Local) Symlink(abs, target string) error {
	if err := os.Symlink(target, abs); err != nil {
		return &os.PathError{Op: "symlink", Path: abs, Err: err}
	}
	return nil
}

// RemoveAll deletes abs recursively; unwritable entries get chmod'd
// first (Os.delete, os.ml:162-192).
func (l *Local) RemoveAll(abs string) error {
	fi, err := os.Lstat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if fi.IsDir() {
		// The directory's owner needs write/search to remove children. Keep
		// original permissions if removal fails and leaves the directory.
		if fi.Mode().Perm()&0o700 != 0o700 {
			if err := os.Chmod(abs, fi.Mode()|0o700); err == nil {
				defer func() { _ = os.Chmod(abs, fi.Mode()) }()
			}
		}
		ents, err := os.ReadDir(abs)
		if err != nil {
			return err
		}
		for _, e := range ents {
			if err := l.RemoveAll(filepath.Join(abs, e.Name())); err != nil {
				return err
			}
		}
		if err := os.Remove(abs); err != nil {
			_ = os.Chmod(abs, 0o700)
			return os.Remove(abs)
		}
		return nil
	}
	err = os.Remove(abs)
	if err != nil && fi.Mode()&0o200 == 0 {
		_ = os.Chmod(abs, 0o600)
		err = os.Remove(abs)
	}
	return err
}

// applyProps sets synced metadata on abs from src props
// (Fileinfo.set / Props.set with diff semantics: only synced bits).
// dstCur is the destination's current props (for mask-merging);
// pass dstCur.Perm=0 for new files.
func applyProps(abs string, src, dstCur core.Props, o *PropOpts) error {
	uid, gid := -1, -1
	var err error
	if o.PS.Owner {
		uid, err = core.ResolveIdentity(src.Uid, src.UidName, false)
		if err != nil {
			return err
		}
	}
	if o.PS.Group {
		gid, err = core.ResolveIdentity(src.Gid, src.GidName, true)
		if err != nil {
			return err
		}
	}
	if o.PS.Owner && src.Uid >= 0 {
		if err := os.Chown(abs, uid, gid); err != nil {
			return errWithPath("chown", abs, err)
		}
	} else if o.PS.Group && src.Gid >= 0 {
		if err := os.Chown(abs, -1, gid); err != nil {
			return errWithPath("chgrp", abs, err)
		}
	}
	// Props.set writes xattrs after ownership and before final permissions.
	// A newly staged read-only file must still be writable while setting them.
	if err := xattr.Apply(abs, src.Xattrs, o.Xattrs); err != nil {
		return err
	}
	// Chown may clear setuid/setgid, so set permissions after ownership.
	mask := o.PS.PermMask
	if !o.DontChmod && mask != 0 {
		newPerm := (src.Perm & mask) | (dstCur.Perm &^ mask)
		mode := os.FileMode(newPerm & 0o777)
		if newPerm&0o1000 != 0 {
			mode |= os.ModeSticky
		}
		if newPerm&0o4000 != 0 {
			mode |= os.ModeSetuid
		}
		if newPerm&0o2000 != 0 {
			mode |= os.ModeSetgid
		}
		if err := os.Chmod(abs, mode); err != nil {
			return errWithPath("chmod", abs, err)
		}
	}
	if o.PS.Times {
		// The pinned reference runtime converts float seconds to a timeval
		// by truncating seconds and microseconds separately. In particular,
		// negative fractional microseconds reach utimes as EINVAL.
		value := core.FloatTime(src.Mtime)
		seconds := int64(value)
		micros := int64((value - float64(seconds)) * 1e6)
		if micros < 0 {
			return errWithPath("utimes", abs, syscall.EINVAL)
		}
		mt := time.Unix(seconds, micros*1000)
		if err := os.Chtimes(abs, mt, mt); err != nil {
			return errWithPath("utimes", abs, err)
		}
	}
	return nil
}

func errWithPath(op, p string, err error) error {
	return &os.PathError{Op: op, Path: p, Err: err}
}

// SetProps applies the synced subset of src's props to abs and returns
// the post-change Info.
func (l *Local) SetProps(abs string, src core.Props, o *PropOpts) (*scan.Info, error) {
	cur, err := l.Lstat(abs)
	if err != nil {
		return nil, err
	}
	if err := applyProps(abs, src, cur.Desc, o); err != nil {
		return nil, err
	}
	options := *statOpts
	options.SyncOwner, options.SyncGroup = o.PS.Owner, o.PS.Group
	options.SyncTimes = o.PS.Times
	options.NumericIDs = o.PS.NumericIDs
	// None means no xattr properties were requested. Preserve that archive
	// state rather than adopting an independently observed destination set.
	if src.Xattrs != "" {
		options.Xattrs = o.Xattrs
	}
	post, err := scan.StatFor(abs, &options)
	if err != nil {
		return nil, err
	}
	if o.Xattrs.Enabled && src.Xattrs != "" && post.Desc.Xattrs != src.Xattrs {
		return nil, fmt.Errorf("extended attributes changed while setting properties on %s", abs)
	}
	return post, nil
}

// TempCleanup removes stale .unison.*.unison.tmp files older than
// 30 days under the root (os.ml:125-155 behavior during scans).
func (l *Local) TempCleanup() {
	infix := TempInfix(l.Canon())
	_ = filepath.Walk(l.RootPath, func(p string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil //nolint:nilerr // best-effort cleanup: skip unreadable entries
		}
		// Only OUR temps (this root's infix) older than 30 days are
		// removed — os.ml:125-155 via update.ml:245-251.
		n := info.Name()
		if !info.IsDir() && strings.HasPrefix(n, ".unison.") &&
			strings.Contains(n, infix) && strings.HasSuffix(n, "unison.tmp") &&
			time.Since(info.ModTime()) > 30*24*time.Hour {
			os.Remove(p)
		}
		return nil
	})
}

// Close is a no-op for local targets.
func (l *Local) Close() error { return nil }

func (l *Local) TreeAt(abs string, opt *scan.Options) (map[string]*scan.Info, map[string]error, error) {
	return scan.Tree(abs, nil, opt)
}
