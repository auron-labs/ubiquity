// Package scan walks a replica root and produces per-path FileInfo,
// then compares snapshots against the archive to produce update items.
// Ported from Unison's update.ml (buildUpdate/checkContentsChange) and
// fileinfo.ml (get/unchanged/stamp).
package scan

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/pred"
)

// Options controls scanning (resolved preferences).
type Options struct {
	IgnoreInodeNumbers bool // ignoreinodenumbers
	Perms              uint32 // perms mask
	SyncOwner          bool
	SyncGroup          bool
	IgnoreCase         bool
	Ignore             *pred.Matcher // ignore set
	IgnoreNot          *pred.Matcher // ignorenot set
}

// Info is the scanned state of one path (Fileinfo.t subset).
type Info struct {
	Typ  core.Type
	Desc core.Props
	Link string
}

// hasInodeNumbers mirrors Fs.hasInodeNumbers: true on POSIX filesystems.
func hasInodeNumbers() bool { return true }

// lstatInfo builds Info for one path. Errors are returned to the caller
// (they become per-path update errors, mirroring update.ml).
func lstatInfo(abs string, opt *Options) (*Info, error) {
	var st syscall.Stat_t
	if err := syscall.Lstat(abs, &st); err != nil {
		return nil, err
	}
	inf := &Info{Desc: core.Props{
		Mtime: st.Mtim.Sec*1e9 + st.Mtim.Nsec,
		Ctime: st.Ctim.Sec*1e9 + st.Ctim.Nsec,
		// Inode masked to 30 bits as in fileinfo.ml:163
		// (int31 marshal compatibility).
		Inode: uint64(st.Ino) & 0x3FFFFFFF,
	}}
	inf.Desc.Perm = uint32(st.Mode) & 0o7777
	if opt.SyncOwner {
		inf.Desc.Uid = int(st.Uid)
	} else {
		inf.Desc.Uid = -1
	}
	if opt.SyncGroup {
		inf.Desc.Gid = int(st.Gid)
	} else {
		inf.Desc.Gid = -1
	}
	switch st.Mode & syscall.S_IFMT {
	case syscall.S_IFREG:
		inf.Typ = core.File
		inf.Desc.Size = int64(st.Size)
	case syscall.S_IFDIR:
		inf.Typ = core.Dir
	case syscall.S_IFLNK:
		inf.Typ = core.Symlink
		tgt, err := os.Readlink(abs)
		if err != nil {
			return nil, err
		}
		inf.Link = tgt
	default:
		// Sockets, devices, fifos: Unison raises a transient error
		// ("not a regular file"); we mark them so detection reports Error.
		inf.Typ = core.Absent
		return inf, fmt.Errorf("not a regular file, directory, or symlink")
	}
	return inf, nil
}

// StatFor stats one absolute path with the given options
// (exported for propagation checks).
func StatFor(abs string, opt *Options) (*Info, error) {
	return lstatInfo(abs, opt)
}

// ignored reports whether path is ignored: matches `ignore` and not
// `ignorenot` (globals.ml shouldIgnore).
func ignored(opt *Options, path string) bool {
	if opt == nil {
		return false
	}
	return pred.Ignored(opt.Ignore, opt.IgnoreNot, path)
}

// Tree scans root (a local absolute path) restricted to the given
// subpaths (empty or [""] means the whole root). Returns per-path Info
// for every visited path including "" (the root itself), and per-path
// errors for entries that could not be stat'ed.
func Tree(root string, subpaths []string, opt *Options) (map[string]*Info, map[string]error, error) {
	res := map[string]*Info{}
	errs := map[string]error{}
	if len(subpaths) == 0 {
		subpaths = []string{""}
	}
	for _, sp := range subpaths {
		abs := filepath.Join(root, filepath.FromSlash(sp))
		err := treeInto(res, errs, abs, sp, opt)
		if err != nil {
			return nil, nil, err
		}
	}
	return res, errs, nil
}

func treeInto(res map[string]*Info, errs map[string]error, abs, rel string, opt *Options) error {
	inf, err := lstatInfo(abs, opt)
	if err != nil {
		if os.IsNotExist(err) && rel == "" {
			return fmt.Errorf("root %s does not exist", abs)
		}
		if inf != nil {
			res[rel] = inf
		}
		errs[rel] = err
		return nil
	}
	res[rel] = inf
	if inf.Typ != core.Dir {
		return nil
	}
	ents, err := os.ReadDir(abs)
	if err != nil {
		errs[rel] = err
		return nil
	}
	for _, e := range ents {
		name := e.Name()
		child := name
		if rel != "" {
			child = rel + "/" + name
		}
		if ignored(opt, child) {
			continue
		}
		if err := treeInto(res, errs, filepath.Join(abs, name), child, opt); err != nil {
			return err
		}
	}
	return nil
}

// Fingerprint computes the SHA-256 digest of a file's contents.
func Fingerprint(abs string) (core.Fingerprint, error) {
	f, err := os.Open(abs)
	if err != nil {
		return core.ZeroFp, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return core.ZeroFp, err
	}
	var fp core.Fingerprint
	copy(fp[:], h.Sum(nil))
	return fp, nil
}

// StampFor computes the detection stamp for a scanned file
// (Fileinfo.stamp).
func StampFor(inf *Info, opt *Options) (core.StampKind, int64) {
	if opt.IgnoreInodeNumbers || !hasInodeNumbers() {
		return core.StampNoStamp, 0
	}
	return core.StampInode, int64(inf.Desc.Inode)
}

// DataClearlyUnchanged mirrors Fpcache.dataClearlyUnchanged plus the
// same-time guard in Fileinfo.unchanged: under fastcheck a file is
// treated as unchanged when mtime, size and inode-stamp all match the
// archive, and the mtime is not suspiciously equal to the scan start.
// SameTime mirrors Props.same_time (props.ml:599-605): when times are
// synced, mtimes compare with 1s granularity tolerance; when not synced
// a delta of exactly one hour is tolerated (DST).
func SameTime(a, b int64, timesSynced bool) bool {
	if timesSynced {
		d := a - b
		if d < 0 {
			d = -d
		}
		return d <= int64(time.Second)
	}
	d := a - b
	if d < 0 {
		d = -d
	}
	return d == 0 || d == int64(time.Hour)
}

// DataClearlyUnchanged mirrors Fpcache.dataClearlyUnchanged plus the
// same-time guard in Fileinfo.unchanged: under fastcheck a file is
// treated as unchanged when mtime, size and inode-stamp all match the
// archive, and the mtime is not suspiciously equal to the scan start.
func DataClearlyUnchanged(fastCheck bool, timesSynced bool, scanStart time.Time, inf *Info, archDesc core.Props, archStamp core.StampKind, archStampVal int64) bool {
	if !fastCheck {
		return false
	}
	if !SameTime(inf.Desc.Mtime, archDesc.Mtime, timesSynced) || inf.Desc.Size != archDesc.Size {
		return false
	}
	// If the file was modified exactly at scan start it could still be
	// being written; treat as changed (Fileinfo.unchanged's t0 check).
	if inf.Desc.Mtime >= scanStart.UnixNano() {
		return false
	}
	switch archStamp {
	case core.StampInode:
		return int64(inf.Desc.Inode) == archStampVal
	case core.StampRescan:
		return false
	default:
		return true
	}
}
