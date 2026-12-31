package session

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/pred"
	"github.com/aaronflorey/unison-rs/internal/prop"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/state"
)

// opBytes is the byte count reported for one recon item in the ops/runs
// statistics tables. The changed side's size wins; for deletions (where
// the changed side records the PREVIOUS props) the archived size of the
// removed content is used.
func opBytes(it core.ReconItem) int64 {
	if it.Move != nil {
		return it.MoveLength()
	}
	b := max(it.Rc2.Size, it.Rc1.Size)
	if b == 0 {
		b = max(it.Rc1.Desc.Size, it.Rc2.Desc.Size, 0)
	}
	return b
}

// opFor describes a recon item's ops row: a Unison-style direction arrow and
// a status of ok|skip|fail.
func opFor(it core.ReconItem, res prop.Result) state.Op {
	action := "copy"
	switch it.Direction {
	case core.Conflict:
		action = "conflict"
	case core.MergeDir:
		action = "merge"
	}
	if it.Problem != "" {
		action = "problem"
	}
	if movePropagates(it) {
		action = "copy+delete"
	}
	if res.Moved {
		action = "move"
	}
	if action == "copy" {
		switch it.Action() {
		case core.ActDelete:
			action = "delete"
		case core.ActSetProps:
			action = "setprops"
		}
	}
	status := "ok"
	if res.Skipped {
		status = "skip"
	}
	if res.Err != nil {
		status = "fail"
	}
	return state.Op{Time: time.Now().Unix(), Action: action, Path: it.Path, Direction: it.Direction.Arrow(), Bytes: opBytes(it), Status: status}
}

// itemTx commits one item's archive rows after its disk change.
type itemTx func(fn func(tx *sql.Tx) error) error

func (r *syncRun) plainTx(ctx context.Context) itemTx {
	return func(fn func(tx *sql.Tx) error) error {
		return r.arch.Tx(context.WithoutCancel(ctx), fn)
	}
}

// propagateItem executes one recon item and updates the archive in a
// per-action transaction, so history advances only after the operation
// succeeds. A plain item's ops row shares that transaction; other outcomes
// (skips, failures, moves, merges) write theirs separately.
func (r *syncRun) propagateItem(ctx context.Context, it core.ReconItem) (res prop.Result) {
	commit, logged := r.plainTx(ctx), false
	defer func() {
		if !logged {
			_ = commit(func(tx *sql.Tx) error { return r.arch.LogOp(tx, opFor(it, res)) })
		}
	}()
	if movePropagates(it) {
		return r.propagateMove(ctx, it)
	}
	return r.propagatePlainItem(ctx, it, func(fn func(tx *sql.Tx) error) error {
		err := commit(func(tx *sql.Tx) error {
			if err := fn(tx); err != nil {
				return err
			}
			// Statistics never fail a synchronization.
			_ = r.arch.LogOp(tx, opFor(it, prop.Result{OK: true}))
			return nil
		})
		logged = err == nil
		return err
	})
}

// physicalPath is where p lives on t: the target of a followed symlink.
func physicalPath(t replica.Target, p string, inf *scan.Info) string {
	if inf != nil && inf.ResolvedPath != "" {
		return inf.ResolvedPath
	}
	return t.Abs(p)
}

func (r *syncRun) propagatePlainItem(ctx context.Context, it core.ReconItem, commit itemTx) (res prop.Result) {
	if it.Problem != "" {
		res.Skipped = true
		return res
	}
	if it.Direction == core.MergeDir {
		res.Err = r.mergeItem(ctx, it)
		res.OK = res.Err == nil
		return res
	}
	if it.Direction == core.Conflict {
		res.Skipped = true
		return res
	}
	srcSide, dstSide := it.Sides()
	srcT, dstT := r.target(srcSide), r.target(dstSide)
	srcSnap, dstSnap := r.snap(srcSide), r.snap(dstSide)
	srcPath, dstPath := it.PathFor(srcSide), it.PathFor(dstSide)
	srcInfo, dstInfo := srcSnap[srcPath], dstSnap[dstPath]
	srcAbs, dstAbs := physicalPath(srcT, srcPath, srcInfo), physicalPath(dstT, dstPath, dstInfo)

	action := it.Action()
	installAbs := dstAbs
	if action != core.ActSetProps && r.keepsConflictCopy(it) {
		var err error
		if installAbs, err = preserveConflict(dstT, dstAbs, dstInfo); err != nil {
			res.Err = err
			return res
		}
	}

	source := it.Content(srcSide)
	// A props update from an unchanged side propagates the archived
	// descriptor, so the time keeps the archive's synced state (files.ml
	// setProp; props.ml:510-514). A changed side contributes its scan.
	propagatedTimeSynced := source.Desc.TimeSynced
	if source.Status != core.Unchanged {
		propagatedTimeSynced = r.PS.Times
	}
	// An override can choose the unchanged side. Its actual snapshot owns
	// the metadata and digest; the changed side's previous props do not.
	if srcInfo != nil {
		source.Desc = srcInfo.Desc
	}

	if action != core.ActSetProps && dstInfo != nil && pred.Ignored(r.Backup, r.BackupNot, dstPath) {
		if err := prop.Verify(dstT, dstAbs, dstPath, dstInfo, r.Prop.Scan); err != nil {
			res.Err = err
			return res
		}
		if err := dstT.Backup(dstPath, dstAbs, r.BackupOptions); err != nil {
			res.Err = err
			return res
		}
	}
	// The synced content's fingerprint comes from the source scan.
	fp := core.ZeroFp
	if srcInfo != nil && srcInfo.Typ == core.File {
		fp = srcInfo.Fp
	}
	writeEntries := func(dstInfoRes *scan.Info, timeSynced *bool) error {
		if err := r.stashCurrent(dstT, dstAbs, dstPath); err != nil {
			return err
		}
		if err := r.stashCurrent(srcT, srcAbs, srcPath); err != nil {
			return err
		}
		return commit(func(tx *sql.Tx) error {
			if srcInfo != nil {
				entry := r.entryFor(srcSide, srcPath, srcInfo, fp)
				if timeSynced != nil {
					entry.Desc.TimeSynced = *timeSynced && entry.Typ == core.File
				}
				if err := r.arch.PutEntry(tx, entry); err != nil {
					return err
				}
			}
			if dstInfoRes != nil {
				dstFp := fp
				if dstInfoRes.Typ == core.File {
					dstFp = dstInfoRes.Fp
				}
				entry := r.entryFor(dstSide, dstPath, dstInfoRes, dstFp)
				if timeSynced != nil {
					entry.Desc.TimeSynced = *timeSynced && entry.Typ == core.File
				}
				if err := r.arch.PutEntry(tx, entry); err != nil {
					return err
				}
			}
			return r.arch.MarkUnflushed(tx, it.PathFor(1), it.PathFor(2))
		})
	}

	switch action {
	case core.ActDelete:
		// Ignored children are not part of the approved state; like
		// upstream, they go with the directory.
		if err := prop.Verify(dstT, dstAbs, dstPath, dstInfo, r.Prop.Scan); err != nil {
			res.Err = err
			return res
		}
		if err := dstT.RemoveAll(dstAbs); err != nil {
			res.Err = err
			return res
		}
		res.Err = commit(func(tx *sql.Tx) error {
			if err := r.arch.DeleteUnder(tx, dstSide, dstPath); err != nil {
				return err
			}
			return r.arch.DeleteUnder(tx, srcSide, srcPath)
		})

	case core.ActSetProps:
		if err := prop.VerifyXattrs(srcT, srcAbs, srcInfo); err != nil {
			res.Err = err
			return res
		}
		post, err := prop.SetProps(dstT, dstAbs, dstPath, source.Desc, r.Prop, dstInfo)
		if err != nil {
			res.Err = err
			return res
		}
		res.Err = writeEntries(post, &propagatedTimeSynced)

	case core.ActCopy:
		var post *scan.Info
		var err error
		switch source.Typ {
		case core.File:
			post, err = prop.CopyFile(srcT, dstT, srcAbs, installAbs, srcInfo, r.Prop, dstInfo)
		case core.Dir:
			res.Err = r.copySubtree(commit, srcSide, srcPath, dstPath, installAbs)
			res.OK = res.Err == nil
			return res
		case core.Symlink:
			post, err = prop.MkSymlink(dstT, installAbs, srcInfo.Link, dstInfo)
		default:
			err = fmt.Errorf("unsupported copy type %v", source.Typ)
		}
		if err != nil {
			res.Err = err
			return res
		}
		res.Err = writeEntries(post, nil)
	}
	res.OK = res.Err == nil
	return res
}

// keepsConflictCopy reports whether copyonconflict preserves the
// destination before propagating onto it: transport.ml passes files.ml
// prepareCopy notDefault = dir <> def.
func (r *syncRun) keepsConflictCopy(it core.ReconItem) bool {
	return r.Prop.CopyOnConflict && it.Direction != it.DefaultDirection
}

// preserveConflict implements files.ml prepareCopy/finishCopy: an existing
// destination is kept as "<abs> (conflict_on_YYYY-MM-DD)" (numbered " #N" on
// collision), and an absent one makes the propagated object arrive as
// "<abs> (conflict_on_YYYY-MM-DD_was_deleted)". It returns where the
// propagated object is installed.
func preserveConflict(t replica.Target, abs string, dstInfo *scan.Info) (string, error) {
	if dstInfo != nil && dstInfo.Typ == core.Dir {
		return abs, nil // shortcut: files.ml copies a directory recursively; port it when copyonconflict must cover directories
	}
	suffix := ""
	if dstInfo == nil {
		suffix = "_was_deleted"
	}
	date := time.Now().Format("2006-01-02")
	var dst string
	for n := 0; ; n++ {
		extra := ""
		if n > 0 {
			extra = fmt.Sprintf(" #%d", n)
		}
		cand := fmt.Sprintf("%s (conflict%s_on_%s%s)", abs, extra, date, suffix)
		if _, err := t.Lstat(cand); os.IsNotExist(err) {
			dst = cand
			break
		} else if err != nil {
			return "", err
		}
	}
	if dstInfo == nil {
		return dst, nil
	}
	if dstInfo.Typ == core.Symlink {
		tmp := replica.TempName(t, dst)
		if err := t.Symlink(tmp, dstInfo.Link); err != nil {
			return "", err
		}
		return abs, t.Rename(tmp, dst)
	}
	rc, err := t.ReadFileAt(abs, 0)
	if err != nil {
		return "", err
	}
	defer rc.Close()
	tmp, err := t.WriteTemp(dst, rc)
	if err != nil {
		return "", err
	}
	// The conflict copy keeps the original file's permission bits (files.ml
	// keeps the copied temp's props); failing to set them does not lose the
	// preserved content.
	_, _ = t.SetProps(tmp, core.Props{Perm: dstInfo.Desc.Perm},
		&replica.PropOpts{PS: core.PropsSync{PermMask: 0o7777}})
	return abs, t.Rename(tmp, dst)
}

// copySubtree copies a created or replaced directory with all its
// descendants: it stages the tree next to the destination and installs it
// with one rename (the flat equivalent of Unison's recursive copy).
func (r *syncRun) copySubtree(commit itemTx, srcSide int, dir, dstDir, dstRoot string) error {
	dstSide := 3 - srcSide
	srcT, dstT := r.target(srcSide), r.target(dstSide)
	srcSnap, dstSnap := r.snap(srcSide), r.snap(dstSide)
	srcRoot := physicalPath(srcT, dir, srcSnap[dir])
	stage := replica.TempName(dstT, dstRoot)
	committed := false
	defer func() {
		if !committed {
			_ = dstT.RemoveAll(stage)
		}
	}()
	var paths []string
	for p := range srcSnap {
		if core.Under(p, dir) {
			paths = append(paths, p)
		}
	}
	core.SortPaths(paths, core.CaseSensitive)
	stagedPath := func(p string) string {
		if p == dir {
			return stage
		}
		rel := p
		if dir != "" {
			rel = strings.TrimPrefix(p, dir+"/")
		}
		return filepath.Join(stage, filepath.FromSlash(r.Case.Compose(rel)))
	}
	for _, p := range paths {
		inf := srcSnap[p]
		sa, da := srcT.Abs(p), stagedPath(p)
		var err error
		switch inf.Typ {
		case core.Dir:
			_, err = dstT.Mkdir(da, 0o777)
		case core.File:
			_, err = prop.CopyFile(srcT, dstT, sa, da, inf, r.Prop, nil)
		case core.Symlink:
			_, err = prop.MkSymlink(dstT, da, inf.Link, nil)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
	}
	// Apply directory properties deepest-first after all data is present.
	// A read-only source directory must not prevent staging its children.
	for _, p := range slices.Backward(paths) {
		if srcSnap[p].Typ != core.Dir {
			continue
		}
		options := *r.Prop
		options.PS.Times = false
		if _, err := prop.MkDir(dstT, stagedPath(p), srcSnap[p], &options); err != nil {
			return err
		}
	}
	if err := prop.Verify(srcT, srcRoot, dir, srcSnap[dir], r.Prop.Scan); err != nil {
		return err
	}
	if err := prop.CommitReplacement(dstT, stage, dstRoot, dstSnap[dstDir]); err != nil {
		return err
	}
	committed = true
	if err := r.stashCurrent(dstT, dstRoot, dstDir); err != nil {
		return err
	}
	if err := r.stashCurrent(srcT, srcRoot, dir); err != nil {
		return err
	}
	// The complete directory is now installed. Replace stale descendant
	// history and save actual post-rename metadata in one transaction.
	return commit(func(tx *sql.Tx) error {
		if err := r.arch.DeleteUnder(tx, srcSide, dir); err != nil {
			return err
		}
		if err := r.arch.DeleteUnder(tx, dstSide, dstDir); err != nil {
			return err
		}
		for _, p := range paths {
			inf := srcSnap[p]
			rel := r.Case.Compose(strings.TrimPrefix(p, dir))
			dp := dstDir + rel
			postAbs := filepath.Join(dstRoot, filepath.FromSlash(strings.TrimPrefix(rel, "/")))
			post, err := dstT.Lstat(postAbs)
			if err != nil {
				return err
			}
			post.Desc.Xattrs, post.XattrPolicy = inf.Desc.Xattrs, inf.XattrPolicy
			post.Desc = r.PS.StripIdentities(post.Desc)
			post.Pseudo = inf.Pseudo
			if err := r.arch.PutEntry(tx, r.entryFor(srcSide, p, inf, inf.Fp)); err != nil {
				return err
			}
			if err := r.arch.PutEntry(tx, r.entryFor(dstSide, dp, post, inf.Fp)); err != nil {
				return err
			}
			pair := [2]string{p, dp}
			if err := r.arch.MarkUnflushed(tx, pair[srcSide-1], pair[dstSide-1]); err != nil {
				return err
			}
		}
		return nil
	})
}

// entryFor builds the archive row for one replica's scanned state. A synced
// file's time is recorded as Time.Synced exactly when times are being
// synchronized (props.ml:573-579, Time.override at props.ml:510-514).
func (s *Settings) entryFor(rep int, p string, inf *scan.Info, fp core.Fingerprint) *state.Entry {
	e := &state.Entry{Replica: rep, Path: p, Typ: inf.Typ, Desc: inf.Desc, Link: inf.Link}
	e.Desc.TimeSynced = s.PS.Times && inf.Typ == core.File
	if inf.Typ == core.File {
		e.Fp = fp
		e.Pseudo = inf.Pseudo
		e.StampKind, e.StampVal = scan.StampFor(inf, s.Prof.Ignoreinodenumbers)
	}
	return e
}
