// Package prop executes reconciliation actions against a pair of
// replica.Targets (local directories or ssh:// replicas — the Target
// abstracts which): copy via read→temp→verify→rename, mkdir, symlink,
// delete, setprops — mirroring files.ml/transport.ml and os.ml
// temp/rename conventions.
package prop

import (
	"context"
	"fmt"
	"github.com/aaronflorey/unison-rs/internal/pred"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/trace"
)

// Options are the resolved preferences propagation depends on.
type Options struct {
	PS                     scan.PropsSync
	Scan                   *scan.Options
	DontChmod              bool
	Rsync                  bool   // use rsync executable for file data (local<->local only)
	RsyncCmd               string // base rsync command ("rsync" or copyprog value)
	RsyncArgs              []string
	MaxErrors              int
	CopyProg, CopyProgRest string
	CopyThreshold          int64
	FullCopy               bool // explicit Copy (merge/diff), rather than updating an existing file
	Context                context.Context
	Output                 io.Writer
	DebugCopy              bool
	// CopyOnConflict preserves the losing side's content as
	// "<name> (conflict_on_YYYY-MM-DD)" when a forced/preferred
	// direction overwrites or deletes a conflicted path
	// (files.ml finishCopy).
	CopyOnConflict bool
}

// Result of one propagated item.
type Result struct {
	Moved   bool // native rename completed; distinct from a compound fallback
	Path    string
	OK      bool
	Skipped bool // conflict/problem — not attempted
	Err     error
	// Archive rows to write after success (per replica).
	Entries map[int]*core.Props // replica -> props actually present post-sync
}

func propOpts(o *Options) *replica.PropOpts {
	result := &replica.PropOpts{PS: o.PS, DontChmod: o.DontChmod}
	if o.Scan != nil {
		result.Xattrs = o.Scan.Xattrs
	}
	return result
}

// checkNoUpdates re-stats the destination before committing a rename or
// delete (files.ml checkNoUpdates). want is what the destination was
// expected to look like from the scan (nil = expected absent).
// Returns the destination's *current* props on success.
func checkNoUpdates(dst replica.Target, abs string, want *scan.Info, scanOpt *scan.Options) (*scan.Info, error) {
	curInfo, err := dst.Lstat(abs)
	if want == nil {
		if os.IsNotExist(err) {
			return &scan.Info{Typ: core.Absent}, nil
		}
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("the file %s has appeared during synchronization", abs)
	}
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("the file %s has been deleted during synchronization", abs)
		}
		return nil, err
	}
	if err := verifyInfo(dst, abs, curInfo, want); err != nil {
		return nil, err
	}
	if want.Typ == core.Dir {
		expected := make(map[string]*scan.Info)
		var add func(string, *scan.Info)
		add = func(p string, inf *scan.Info) {
			expected[p] = inf
			for name, child := range inf.Children {
				cp := name
				if p != "" {
					cp = p + "/" + name
				}
				add(cp, child)
			}
		}
		add("", want)
		var follow []string
		for p, inf := range expected {
			if p != "" && inf.ResolvedPath != "" {
				if scanOpt != nil && scanOpt.PathPrefix != "" {
					p = scanOpt.PathPrefix + "/" + p
				}
				follow = append(follow, "Regex "+regexp.QuoteMeta(p))
			}
		}
		matcher, err := pred.NewMatcher(follow, false)
		if err != nil {
			return nil, err
		}
		approved := &scan.Options{SyncOwner: true, SyncGroup: true, Follow: matcher, FollowSpecs: follow}
		if scanOpt != nil {
			*approved = *scanOpt
			approved.Follow, approved.FollowSpecs = matcher, follow
		}
		current, errs, err := dst.TreeAt(abs, approved)
		if err != nil {
			return nil, err
		}
		if len(errs) != 0 {
			return nil, fmt.Errorf("cannot verify directory %s: %v", abs, errs)
		}
		if len(current) != len(expected) {
			return nil, fmt.Errorf("directory %s changed during synchronization", abs)
		}
		for p, inf := range expected {
			if current[p] == nil {
				return nil, fmt.Errorf("path %s disappeared during synchronization", p)
			}
			if err := verifyInfo(dst, filepath.Join(abs, filepath.FromSlash(p)), current[p], inf); err != nil {
				return nil, err
			}
		}
	}
	return curInfo, nil
}

func verifyInfo(dst replica.Target, abs string, current, want *scan.Info) error {
	if current.Typ != want.Typ {
		return fmt.Errorf("the file %s has been modified during synchronization", abs)
	}
	if want.Typ == core.File && want.Pseudo {
		// update.ml explainUpdate cannot compare real contents/properties
		// against an archived pseudo-fingerprint. Read errors still abort.
		if want.XattrPolicy != nil {
			if _, err := dst.ReadXattrs(abs, *want.XattrPolicy); err != nil {
				return err
			}
		}
		_, err := dst.Fingerprint(abs)
		return err
	}
	if current.Desc.Mtime != want.Desc.Mtime ||
		current.Desc.Size != want.Desc.Size || current.Desc.Inode != want.Desc.Inode ||
		current.Link != want.Link {
		return fmt.Errorf("the file %s has been modified during synchronization", abs)
	}
	if current.Typ != core.Symlink &&
		((current.Desc.Perm^want.Desc.Perm)&want.PermMask != 0 ||
			want.Desc.Uid >= 0 && current.Desc.Uid != want.Desc.Uid ||
			want.Desc.Gid >= 0 && current.Desc.Gid != want.Desc.Gid) {
		return fmt.Errorf("properties of %s changed during synchronization", abs)
	}
	if err := VerifyXattrs(dst, abs, want); err != nil {
		return err
	}
	if want.Typ == core.File {
		if want.Fp == core.ZeroFp {
			return fmt.Errorf("missing detected destination fingerprint: %s", abs)
		}
		fp, err := dst.Fingerprint(abs)
		if err != nil {
			return err
		}
		if fp != want.Fp {
			return fmt.Errorf("contents of %s changed during synchronization", abs)
		}
	}
	return nil
}

// VerifyXattrs checks the selected attribute version before using or replacing it.
func VerifyXattrs(target replica.Target, abs string, want *scan.Info) error {
	if want == nil || want.XattrPolicy == nil {
		return nil
	}
	attrs, err := target.ReadXattrs(abs, *want.XattrPolicy)
	if err != nil {
		return err
	}
	if attrs != want.Desc.Xattrs {
		return fmt.Errorf("extended attributes of %s changed during synchronization", abs)
	}
	return nil
}

// CopyFile copies src->dst atomically: data goes to a temp file in the
// destination directory (rsync when both sides are local, streamed
// otherwise), synced props are applied to the temp file, the
// destination is re-verified, then renamed into place.
func CopyFile(src, dst replica.Target, srcAbs, dstAbs string, srcInfo *scan.Info, o *Options, dstExpected *scan.Info) (*scan.Info, error) {
	if srcInfo == nil || srcInfo.Typ != core.File {
		return nil, fmt.Errorf("missing scanned source file: %s", srcAbs)
	}
	expected := srcInfo.Fp
	if expected == core.ZeroFp {
		return nil, fmt.Errorf("missing detected source fingerprint: %s", srcAbs)
	}
	if logger := trace.FromContext(o.Context); logger != nil {
		logger.Debugf("copy", "Copying %s to %s (%d bytes)\n", srcAbs, dstAbs, srcInfo.Desc.Size)
	}
	var tmp string
	ok := false
	keepPartial := false
	defer func() {
		if !ok && !keepPartial && tmp != "" {
			dst.RemoveTmp(tmp)
		}
	}()
	if strings.HasPrefix(src.Canon(), "ssh://") || strings.HasPrefix(dst.Canon(), "ssh://") {
		keepPartial = true
		var err error
		tmp, err = copyResumable(src, dst, srcAbs, dstAbs, srcInfo, dstExpected, o)
		if err != nil {
			return nil, err
		}
	} else if o.Rsync && replica.IsLocal(src) && replica.IsLocal(dst) {
		// Local fast path: rsync (or copyprog) straight to the temp name.
		// -L: a `follow`-matched symlink reaches here as File type and
		// must copy the target's contents (fileinfo.ml follow).
		var err error
		tmp, err = dst.WriteTemp(dstAbs, strings.NewReader(""))
		if err != nil {
			return nil, err
		}
		args := append(append([]string{"-L"}, o.RsyncArgs...), srcAbs, tmp)
		cmd := exec.Command(o.RsyncCmd, args...)
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("rsync: %s: %w", strings.TrimSpace(string(out)), err)
		}
	} else {
		rc, err := src.ReadFile(srcAbs)
		if err != nil {
			return nil, err
		}
		tmp, err = dst.WriteTemp(dstAbs, rc)
		rc.Close()
		if err != nil {
			return nil, err
		}
	}
	// Verification binds both the temporary bytes and the surviving source
	// to the version approved by reconciliation, including streamed transfers.
	got, err := dst.Fingerprint(tmp)
	if err != nil {
		return nil, err
	}
	if srcInfo.Pseudo {
		expected = got
	}
	if got != expected {
		return nil, fmt.Errorf("transferred content of %s does not match its detected fingerprint", srcAbs)
	}
	current, err := src.Fingerprint(srcAbs)
	if err != nil {
		return nil, err
	}
	if current != expected {
		return nil, fmt.Errorf("source %s changed during synchronization", srcAbs)
	}
	if err := VerifyXattrs(src, srcAbs, srcInfo); err != nil {
		return nil, err
	}
	properties, options := srcInfo.Desc, propOpts(o)
	if dstExpected != nil && dstExpected.Typ == core.File && !o.DontChmod {
		// Unsynchronized bits belong to the existing destination, not to
		// the newly created temp file or the process umask.
		properties.Perm = (properties.Perm & o.PS.PermMask) | (dstExpected.Desc.Perm &^ o.PS.PermMask)
		options.PS.PermMask = 0o7777
	}
	post, err := dst.SetProps(tmp, properties, options)
	if err != nil {
		return nil, err
	}
	if err := CommitReplacement(dst, tmp, dstAbs, dstExpected); err != nil {
		return nil, fmt.Errorf("rename over %s: %w", dstAbs, err)
	}
	ok = true
	// The archive entry records the destination's actual post-sync
	// state; SetProps already forced synced fields to the source's
	// values, so a fresh stat is the truth.
	final, err := dst.Lstat(dstAbs)
	if err != nil {
		return nil, err
	}
	final.Desc.Xattrs, final.XattrPolicy = post.Desc.Xattrs, post.XattrPolicy
	final.Desc.Uid, final.Desc.UidName = post.Desc.Uid, post.Desc.UidName
	final.Desc.Gid, final.Desc.GidName = post.Desc.Gid, post.Desc.GidName
	final.Pseudo, final.Fp = srcInfo.Pseudo, srcInfo.Fp
	return final, nil
}

// MkDir creates dst directory (recursively as needed) and applies props.
func MkDir(dst replica.Target, dstAbs string, srcInfo *scan.Info, o *Options) (*scan.Info, error) {
	if _, err := dst.Mkdir(dstAbs, 0o777); err != nil {
		return nil, err
	}
	post, err := dst.SetProps(dstAbs, srcInfo.Desc, propOpts(o))
	if err != nil {
		return nil, err
	}
	res := *post
	return &res, nil
}

// MkSymlink creates symlink dstAbs -> target atomically.
func MkSymlink(dst replica.Target, dstAbs, target string, o *Options, dstExpected *scan.Info) (*scan.Info, error) {
	tmp := replica.TempName(dst.Canon(), dstAbs)
	if err := dst.Symlink(tmp, target); err != nil {
		return nil, fmt.Errorf("symlink %s: %w", dstAbs, err)
	}
	if err := CommitReplacement(dst, tmp, dstAbs, dstExpected); err != nil {
		dst.RemoveTmp(tmp)
		return nil, err
	}
	return &scan.Info{Typ: core.Symlink, Link: target}, nil
}

// Delete removes dstAbs (files/symlinks unlink; dirs recursively),
// mirroring Os.delete incl. unwritable-directory chmod handling.
func Delete(dst replica.Target, dstAbs string, o *Options, dstExpected *scan.Info) error {
	if _, err := checkNoUpdates(dst, dstAbs, dstExpected, nil); err != nil {
		return err
	}
	return dst.RemoveAll(dstAbs)
}

// SetProps applies synced props on an unchanged-content path.
func SetProps(dst replica.Target, dstAbs, path string, src core.Props, o *Options, expected *scan.Info) (*scan.Info, error) {
	var scanOpt *scan.Options
	if o != nil && o.Scan != nil {
		approved := *o.Scan
		approved.PathPrefix = path
		scanOpt = &approved
	}
	if _, err := checkNoUpdates(dst, dstAbs, expected, scanOpt); err != nil {
		return nil, err
	}
	options := propOpts(o)
	if expected != nil && expected.Typ == core.Dir {
		options.PS.Times = false
	}
	// Time.diff (props.ml:526): a time similar to the destination's is not
	// applied again.
	if expected != nil && expected.Typ == core.File && expected.Desc.TimeSynced && src.TimeSynced &&
		scan.SameTime(expected.Desc.Mtime, src.Mtime, true) {
		options.PS.Times = false
	}
	post, err := dst.SetProps(dstAbs, src, options)
	if err != nil {
		return nil, err
	}
	// Only metadata was approved. Never archive newly observed content under
	// the previous digest, including an edit made while applying properties.
	if expected != nil && expected.Typ == core.File {
		if expected.Pseudo {
			post.Pseudo, post.Fp = true, expected.Fp
			return post, nil
		}
		fp, err := dst.Fingerprint(dstAbs)
		if err != nil {
			return nil, err
		}
		if post.Typ != core.File || post.Desc.Size != expected.Desc.Size || fp != expected.Fp {
			return nil, fmt.Errorf("contents of %s changed while applying properties", dstAbs)
		}
		post.Fp = fp
	}
	return post, nil
}
