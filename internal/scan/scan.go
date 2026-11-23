// Package scan walks a replica root and produces per-path FileInfo,
// then compares snapshots against the archive to produce update items.
// Ported from Unison's update.ml (buildUpdate/checkContentsChange) and
// fileinfo.ml (get/unchanged/stamp).
package scan

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/pred"
	"github.com/aaronflorey/unison-rs/internal/xattr"
)

// Options controls scanning (resolved preferences).
type Options struct {
	UnsafeNewFiles     bool // fastercheckUNSAFE: pseudo-fingerprints for newly discovered files only
	Xattrs             xattr.Options
	TrackRoot          bool   // retain the empty-path root node
	AllowMissingRoot   bool   // an absent root is a missing snapshot, not a scan error
	IgnoreInodeNumbers bool   // ignoreinodenumbers
	Perms              uint32 // perms mask
	SyncOwner          bool
	SyncGroup          bool
	SyncTimes          bool // times: regular-file modification times are Synced (props.ml:573-579)
	NumericIDs         bool
	IgnoreCase         bool
	Latin1             bool          // unicode=false: compare Latin-1 bytes, not UTF-8 characters
	PathPrefix         string        // root-relative path when scanning a subtree for verification
	Ignore             *pred.Matcher // ignore set (compiled)
	IgnoreNot          *pred.Matcher // ignorenot set (compiled)
	Immutable          *pred.Matcher // directories whose existing children retain their archive versions
	ImmutableNot       *pred.Matcher
	// IgnoreSpecs/IgnoreNotSpecs carry the raw PATHSPEC strings so a
	// remote scan (replica.SSH.Tree) can recompile the same matchers
	// server-side; locally the compiled fields above are authoritative.
	IgnoreSpecs    []string
	IgnoreNotSpecs []string
	// LinksOff == links=false: symlinks are silently skipped
	// (fileinfo.ml shouldIgnore) unless `follow` matches.
	LinksOff bool
	// Follow dereferences symlinks matching these patterns
	// (fileinfo.ml: the lstat becomes a stat of the target).
	Follow      *pred.Matcher
	FollowSpecs []string
	// Fingerprint overrides file-content hashing; used for remote roots
	// whose files are not locally readable. nil => local Fingerprint.
	Fingerprint func(abs string) (core.Fingerprint, error)
}

// fingerprintFor hashes abs via the override or locally.
func fingerprintFor(opt *Options, abs string) (core.Fingerprint, error) {
	if opt != nil && opt.Fingerprint != nil {
		return opt.Fingerprint(abs)
	}
	return Fingerprint(abs)
}

// Info is the scanned state of one path (Fileinfo.t subset).
type Info struct {
	Pseudo       bool         // the detected content version is a path/length pseudo-fingerprint
	XattrPolicy  *xattr.Specs // filter used to approve Desc.Xattrs
	PermMask     uint32       // permission bits approved for synchronization and destructive revalidation
	ResolvedPath string       // physical target when this entry was explicitly followed
	// Children retains the complete scanned subtree for destructive-operation checks.
	Children map[string]*Info
	// HasEntries is set for a directory containing any entry other than a
	// transfer temporary, ignored entries included (update.ml getChildren).
	HasEntries bool
	// Fp is the content version established by detection, never a fresh post-copy digest.
	Fp   core.Fingerprint
	Typ  core.Type
	Desc core.Props
	Link string
}

// hasInodeNumbers mirrors Fs.hasInodeNumbers: true on POSIX filesystems.
func hasInodeNumbers() bool { return true }

// lstatInfo builds Info for one path. Errors are returned to the caller
// (they become per-path update errors, mirroring update.ml).
// rel is the root-relative path used for `follow` matching ("" for
// out-of-scan callers, which never follow).
func lstatInfo(abs, rel string, opt *Options) (*Info, error) {
	var st syscall.Stat_t
	if err := syscall.Lstat(abs, &st); err != nil {
		return nil, err
	}
	// fileinfo.ml: `follow` turns the lstat into a stat of the target
	// (dangling/looping targets surface as per-path errors).
	resolved := ""
	if st.Mode&syscall.S_IFMT == syscall.S_IFLNK && opt != nil &&
		opt.Follow != nil && opt.Follow.Test(rel) {
		if err := syscall.Stat(abs, &st); err != nil {
			return nil, err
		}
		var err error
		resolved, err = filepath.EvalSymlinks(abs)
		if err != nil {
			return nil, err
		}
	}
	mtime, ctime := statTimes(&st)
	inf := &Info{ResolvedPath: resolved, PermMask: opt.Perms, Desc: core.Props{
		Mtime: mtime,
		Ctime: ctime,
		// Inode masked to 30 bits as in fileinfo.ml:163
		// (int31 marshal compatibility).
		Inode: st.Ino & 0x3FFFFFFF,
	}}
	inf.Desc.Perm = uint32(st.Mode) & 0o7777 //nolint:unconvert // Stat_t.Mode width differs across GOOS
	if opt.SyncOwner {
		inf.Desc.Uid = int(st.Uid)
		if !opt.NumericIDs {
			inf.Desc.UidName = core.IdentityName(inf.Desc.Uid, false)
		}
	} else {
		inf.Desc.Uid = -1
	}
	if opt.SyncGroup {
		inf.Desc.Gid = int(st.Gid)
		if !opt.NumericIDs {
			inf.Desc.GidName = core.IdentityName(inf.Desc.Gid, true)
		}
	} else {
		inf.Desc.Gid = -1
	}
	switch st.Mode & syscall.S_IFMT {
	case syscall.S_IFREG:
		inf.Typ = core.File
		inf.Desc.Size = st.Size
		inf.Desc.TimeSynced = opt.SyncTimes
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
		return inf, errors.New("not a regular file, directory, or symlink")
	}
	if opt.Xattrs.Enabled && (inf.Typ == core.File || inf.Typ == core.Dir) {
		encoded, err := xattr.Read(abs, opt.Xattrs)
		if err != nil {
			return nil, err
		}
		inf.Desc.Xattrs = encoded
		if inf.Desc.Xattrs != "" {
			policy := opt.Xattrs.Specs
			inf.XattrPolicy = &policy
		}
	}
	return inf, nil
}

// StatFor stats one absolute path with the given options
// (exported for propagation checks; never follows `follow`).
func StatFor(abs string, opt *Options) (*Info, error) {
	return lstatInfo(abs, "", opt)
}

// isSymlinkNow reports whether root/path currently exists as a symlink
// on disk (for links=false archive preservation in Detect).
func isSymlinkNow(root, p string) bool {
	var st syscall.Stat_t
	return syscall.Lstat(filepath.Join(root, filepath.FromSlash(p)), &st) == nil &&
		st.Mode&syscall.S_IFMT == syscall.S_IFLNK
}

// ignored reports whether path is ignored: matches `ignore` and not
// `ignorenot` (globals.ml shouldIgnore).
func ignored(opt *Options, path string) bool {
	if opt == nil {
		return false
	}
	return pred.Ignored(opt.Ignore, opt.IgnoreNot, path)
}

func prefixedPath(opt *Options, path string) string {
	if opt != nil && opt.PathPrefix != "" && path != "" {
		return opt.PathPrefix + "/" + path
	}
	return path
}

// ignoredPath includes ancestors: ignorenot cannot rescue a child beneath
// a directory the traversal never entered.
func ignoredPath(opt *Options, p string) bool {
	for {
		if core.IsTempName(p) || ignored(opt, p) {
			return true
		}
		if p == "" {
			return false
		}
		p = core.Parent(p)
	}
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
		var err error
		sp, err = core.NormalizePath(sp)
		if err != nil {
			return nil, nil, err
		}
		if opt.IgnoreCase {
			sp, err = caseSubpath(root, sp, opt.Latin1)
			if err != nil {
				errs[sp] = err
				continue
			}
		}
		if ignoredPath(opt, prefixedPath(opt, sp)) {
			continue
		}
		abs := filepath.Join(root, filepath.FromSlash(sp))
		err = treeInto(res, errs, abs, sp, opt)
		if err != nil {
			return nil, nil, err
		}
	}
	return res, errs, nil
}

func treeInto(res map[string]*Info, errs map[string]error, abs, rel string, opt *Options) error {
	if opt.IgnoreCase && !opt.Latin1 && !core.ValidUnicodeFilename(rel) {
		errs[rel] = fmt.Errorf("filename is not valid Unicode: %q", rel)
		return nil
	}
	inf, err := lstatInfo(abs, prefixedPath(opt, rel), opt)
	if err != nil {
		if os.IsNotExist(err) && rel == "" {
			if opt.AllowMissingRoot {
				return nil
			}
			return fmt.Errorf("root %s does not exist", abs)
		}
		if os.IsNotExist(err) && rel != "" {
			// A genuinely absent subpath is a creation/deletion input, not
			// a scan failure. A present dangling followed link stays an error.
			var st syscall.Stat_t
			if statErr := syscall.Lstat(abs, &st); os.IsNotExist(statErr) {
				return nil
			}
		}
		if inf != nil {
			res[rel] = inf
		}
		errs[rel] = err
		return nil
	}
	// links=false: symlinks are silently skipped entirely
	// (fileinfo.ml shouldIgnore; archive entries preserved).
	if inf.Typ == core.Symlink && opt != nil && opt.LinksOff {
		return nil
	}
	res[rel] = inf
	if inf.Typ != core.Dir {
		return nil
	}
	ents, err := os.ReadDir(abs)
	if err != nil {
		errs[rel] = err
		return nil //nolint:nilerr // recorded in errs; walk continues past unreadable dirs
	}
	for _, e := range ents {
		name := e.Name()
		child := name
		if rel != "" {
			child = rel + "/" + name
		}
		if core.IsTempName(child) {
			continue
		}
		inf.HasEntries = true
		if ignored(opt, prefixedPath(opt, child)) {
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

// SameTime mirrors Props.same_time (props.ml:599-605). bothSynced is true
// when both values are Time.Synced: truncated seconds then differ by at
// most one. Otherwise a delta of exactly one hour is tolerated (DST).
func SameTime(a, b int64, bothSynced bool) bool {
	if bothSynced {
		d := int64(core.FloatTime(a)) - int64(core.FloatTime(b))
		return d >= -1 && d <= 1
	}
	d := core.FloatTime(a) - core.FloatTime(b)
	return d == 0 || d == 3600 || d == -3600
}

// DataClearlyUnchanged mirrors Fpcache.dataClearlyUnchanged plus the
// same-time guard in Fileinfo.unchanged: under fastcheck a file is
// treated as unchanged when mtime, size and inode-stamp all match the
// archive, and the mtime is not suspiciously equal to the scan start.
func DataClearlyUnchanged(fastCheck bool, scanStart time.Time, inf *Info, archDesc core.Props, archStamp core.StampKind, archStampVal int64) bool {
	if !fastCheck {
		return false
	}
	if !SameTime(inf.Desc.Mtime, archDesc.Mtime, inf.Desc.TimeSynced && archDesc.TimeSynced) || inf.Desc.Size != archDesc.Size {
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

// caseSubpath resolves user-requested path spelling on case-sensitive hosts.
func caseSubpath(root, subpath string, latin1 ...bool) (string, error) {
	latin := len(latin1) > 0 && latin1[0]
	if subpath == "" {
		return "", nil
	}
	parts := strings.Split(subpath, "/")
	actual := []string{}
	for i, part := range parts {
		entries, err := os.ReadDir(filepath.Join(append([]string{root}, actual...)...))
		if err != nil {
			p := strings.Join(append(actual, parts[i:]...), "/")
			if os.IsNotExist(err) {
				return p, nil
			}
			return p, err
		}
		match := ""
		for _, entry := range entries {
			if core.FoldCase(entry.Name(), latin) == core.FoldCase(part, latin) {
				if match != "" {
					return subpath, fmt.Errorf("case-insensitive filename collision at %s", part)
				}
				match = entry.Name()
			}
		}
		if match == "" {
			return strings.Join(append(actual, parts[i:]...), "/"), nil
		}
		actual = append(actual, match)
	}
	return strings.Join(actual, "/"), nil
}
