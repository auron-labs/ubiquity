package session

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/pred"
	"github.com/aaronflorey/unison-rs/internal/prop"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/state"
	"github.com/aaronflorey/unison-rs/internal/trace"
)

type nativeMove struct {
	source    int
	old, new  [2]string
	reverting bool
}

// movePropagates reports a move row that propagation executes as a move,
// natively or by transport.ml moveFallback.
func movePropagates(it core.ReconItem) bool {
	return it.Move != nil && it.Problem == "" && it.Propagates()
}

// The four doMove cases in transport.ml. Modified move sources require the
// compound fallback; a reverted move must not resurrect an overwritten target.
func nativeMovePlan(it core.ReconItem) *nativeMove {
	side, dstSide := it.Sides()
	src, dst := it.Content(side), it.Content(dstSide)
	otherSrc, otherDst := it.Move.Other.Content(side), it.Move.Other.Content(dstSide)
	eligible := src.Status == core.MovedOut && dst.ContentUnchanged() ||
		src.ContentUnchanged() && dst.Status == core.MovedOut && otherSrc.Typ == core.Absent ||
		src.Status == core.MovedIn && otherDst.ContentUnchanged() ||
		src.Typ == core.Absent && dst.Status == core.MovedIn && otherSrc.ContentUnchanged()
	if !eligible {
		return nil
	}
	p := &nativeMove{source: side, reverting: side != it.Move.Side}
	for replica := 1; replica <= 2; replica++ {
		oldItem, newItem := it, it.Move.Other
		if it.Content(it.Move.Side).Status == core.MovedIn {
			oldItem, newItem = newItem, oldItem
		}
		p.old[replica-1], p.new[replica-1] = oldItem.PathFor(replica), newItem.PathFor(replica)
	}
	return p
}

func (r *syncRun) propagateMove(ctx context.Context, it core.ReconItem) prop.Result {
	plan := nativeMovePlan(it)
	if plan == nil {
		return r.propagateMoveFallback(ctx, it)
	}
	var result prop.Result
	targets, snaps := r.targets, r.snaps
	src, dst := plan.source-1, 2-plan.source
	from, to, live, absent := plan.old[dst], plan.new[dst], plan.new[src], plan.old[src]
	if plan.reverting {
		from, to, live, absent = plan.new[dst], plan.old[dst], plan.old[src], plan.new[src]
	}
	sourceInfo, fromInfo, toInfo := snaps[src][live], snaps[dst][from], snaps[dst][to]
	if sourceInfo == nil || fromInfo == nil {
		result.Err = fmt.Errorf("missing scanned move source for %s", it.Path)
		return result
	}
	sourceAbs := physicalPath(targets[src], live, sourceInfo)
	fromAbs, toAbs := physicalPath(targets[dst], from, fromInfo), physicalPath(targets[dst], to, toInfo)
	for _, check := range []struct {
		target   replica.Target
		abs, rel string
		info     *scan.Info
	}{
		{targets[src], sourceAbs, live, sourceInfo},
		{targets[src], targets[src].Abs(absent), absent, nil},
		{targets[dst], fromAbs, from, fromInfo},
		{targets[dst], toAbs, to, toInfo},
	} {
		if err := prop.Verify(check.target, check.abs, check.rel, check.info, r.Prop.Scan); err != nil {
			result.Err = err
			return result
		}
	}
	// Keep independent per-replica metadata/inodes from the last common state.
	var previous [2]map[string]*state.Entry
	for side := range previous {
		entries, err := r.arch.Load(side + 1)
		if err != nil {
			result.Err = err
			return result
		}
		previous[side] = entries
	}
	if err := r.ensureMoveParents(targets[src], targets[dst], live, to); err != nil {
		result.Err = err
		return result
	}
	if pred.Ignored(r.Backup, r.BackupNot, to) && toInfo != nil {
		if err := targets[dst].Backup(to, toAbs, r.BackupOptions); err != nil {
			result.Err = err
			return result
		}
	}
	installAbs := toAbs
	if r.keepsConflictCopy(it) {
		var err error
		if installAbs, err = preserveConflict(targets[dst], toAbs, toInfo); err != nil {
			result.Err = err
			return result
		}
	}
	logger := trace.FromContext(ctx)
	if err := logger.Log(fmt.Sprintf("[BGN] Moving/renaming file %s --> %s on %s\n", from, to, rootLabel(targets[dst]))); err != nil {
		result.Err = err
		return result
	}
	if err := prop.CommitReplacement(targets[dst], fromAbs, installAbs, toInfo); err != nil {
		if errors.Is(err, syscall.EXDEV) {
			logger.Debugf("transport", "Attempt to rename across filesystems failed. Falling back to copy + delete.\n")
			result = r.propagateMoveFallback(ctx, it)
			if result.OK {
				result.Err = logger.Log("[END] Moving/renaming file " + from + "\n")
				result.OK = result.Err == nil
			}
			return result
		}
		result.Err = err
		return result
	}
	result.Moved = true
	// The rename cannot be rolled back after this point. Checkpoint the common
	// content/history before property work, even if cancellation has arrived.
	checkpoint := context.WithoutCancel(ctx)
	if err := r.arch.Tx(checkpoint, func(tx *sql.Tx) error {
		for side, entries := range previous {
			oldPath, newPath := plan.old[side], plan.new[side]
			if err := r.arch.DeleteUnder(tx, side+1, newPath); err != nil {
				return err
			}
			if plan.reverting {
				continue
			}
			if err := r.arch.DeleteUnder(tx, side+1, oldPath); err != nil {
				return err
			}
			for p, entry := range entries {
				if !core.Under(p, oldPath) {
					continue
				}
				cp := *entry
				cp.Replica, cp.Path = side+1, newPath+strings.TrimPrefix(p, oldPath)
				// Update.stripArchive (update.ml:2963-2977) runs on the moved
				// subtree: times are NotSynced unless they are being synced now.
				cp.Desc.TimeSynced = cp.Desc.TimeSynced && r.PS.Times
				if err := r.arch.PutEntry(tx, &cp); err != nil {
					return err
				}
				below := strings.TrimPrefix(p, oldPath)
				if err := r.arch.MarkUnflushed(tx, plan.new[0]+below, plan.new[1]+below); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		result.Err = err
		return result
	}
	propertyAbs := toAbs
	if !plan.reverting && r.Case == core.CaseUnicodeInsensitive {
		// Source moveLocal normalizes the new physical basename, but setProp
		// still translates the original global spelling. For an NFD basename
		// this lookup fails after the rename; retain the completed history.
		rawNew := it.Move.Other.Path
		if it.Content(it.Move.Side).Status == core.MovedIn {
			rawNew = it.Path
		}
		propertyAbs = filepath.Join(filepath.Dir(toAbs), path.Base(rawNew))
	}
	post, err := prop.SetProps(targets[dst], propertyAbs, to, sourceInfo.Desc, r.Prop, fromInfo)
	if err != nil {
		result.Err = err
		return result
	}
	if err := r.stashCurrent(targets[src], sourceAbs, live); err != nil {
		result.Err = err
		return result
	}
	if err := r.stashCurrent(targets[dst], toAbs, to); err != nil {
		result.Err = err
		return result
	}
	if err := r.arch.Tx(checkpoint, func(tx *sql.Tx) error {
		if err := r.arch.PutEntry(tx, r.entryFor(src+1, live, sourceInfo, sourceInfo.Fp)); err != nil {
			return err
		}
		if err := r.arch.PutEntry(tx, r.entryFor(dst+1, to, post, sourceInfo.Fp)); err != nil {
			return err
		}
		var pair [2]string
		pair[src], pair[dst] = live, to
		return r.arch.MarkUnflushed(tx, pair[0], pair[1])
	}); err != nil {
		result.Err = err
		return result
	}
	if err := logger.Log("[END] Moving/renaming file " + from + "\n"); err != nil {
		result.Err = err
		return result
	}
	result.OK = true
	return result
}

func (r *syncRun) ensureMoveParents(source, destination replica.Target, live, to string) error {
	parent := core.Parent(to)
	if parent == "" {
		return nil
	}
	if _, err := destination.Lstat(destination.Abs(parent)); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := r.ensureMoveParents(source, destination, core.Parent(live), parent); err != nil {
		return err
	}
	sourceParent := source.Abs(core.Parent(live))
	info, err := source.Lstat(sourceParent)
	if err != nil {
		return err
	}
	info.Desc = r.PS.StripIdentities(info.Desc)
	if r.PS.Xattrs {
		info.Desc.Xattrs, err = source.ReadXattrs(sourceParent, r.Xattrs.Specs)
		if err != nil {
			return err
		}
	}
	abs := filepath.Dir(destination.Abs(to))
	if _, err := destination.Mkdir(abs, os.FileMode(info.Desc.Perm)); err != nil {
		return err
	}
	options := &replica.PropOpts{PS: r.PS, DontChmod: r.Prop.DontChmod, Xattrs: r.Xattrs}
	options.PS.Times = false
	_, err = destination.SetProps(abs, info.Desc, options)
	return err
}

// moveFallback in transport.ml executes two ordinary actions, retaining one
// UI decision/audit row. Each successful subaction checkpoints its own history.
func (r *syncRun) propagateMoveFallback(ctx context.Context, it core.ReconItem) prop.Result {
	var result prop.Result
	src, dst := it.Sides()
	primary, other := it.WithoutMove(), it.Move.Other
	rows := []core.ReconItem{primary, other}
	if it.Content(src).Status == core.MovedOut || it.Content(dst).Status == core.MovedIn {
		rows[0], rows[1] = rows[1], rows[0]
	}
	logger := trace.FromContext(ctx)
	for _, row := range rows {
		row.Direction = it.Direction
		row.DefaultDirection = it.DefaultDirection
		begin, end := actionMessages(row, r.targets[0], r.targets[1])
		if begin != "" {
			if err := logger.Log(begin); err != nil {
				result.Err = err
				return result
			}
		}
		res := r.propagatePlainItem(ctx, row, r.plainTx(ctx))
		if !res.OK {
			result.Err, result.Skipped = res.Err, res.Skipped
			return result
		}
		if end != "" {
			if err := logger.Log(end); err != nil {
				result.Err = err
				return result
			}
		}
	}
	result.OK = true
	return result
}
