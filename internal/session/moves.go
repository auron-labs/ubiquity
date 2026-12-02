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

// The four doMove cases in transport.ml. Modified move sources require the
// compound fallback; a reverted move must not resurrect an overwritten target.
func nativeMovePlan(it core.ReconItem) *nativeMove {
	if it.Move == nil {
		return nil
	}
	side := 1
	if it.Direction == core.Replica2ToReplica1 {
		side = 2
	} else if it.Direction != core.Replica1ToReplica2 {
		return nil
	}
	src, dst := it.Content(side), it.Content(3-side)
	otherSrc, otherDst := it.Move.Other.Content(side), it.Move.Other.Content(3-side)
	unchanged := func(rc core.ReplicaContent) bool {
		return rc.Status == core.Unchanged || rc.Status == core.PropsChanged
	}
	eligible := src.Status == core.MovedOut && unchanged(dst) ||
		unchanged(src) && dst.Status == core.MovedOut && otherSrc.Typ == core.Absent ||
		src.Status == core.MovedIn && unchanged(otherDst) ||
		src.Typ == core.Absent && dst.Status == core.MovedIn && unchanged(otherSrc)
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

func propagateMove(ctx context.Context, s *Settings, t1, t2 replica.Target, it core.ReconItem,
	snap1, snap2 map[string]*scan.Info, arch *state.Archive,
) prop.Result {
	plan := nativeMovePlan(it)
	if plan == nil {
		return propagateMoveFallback(ctx, s, t1, t2, it, snap1, snap2, arch)
	}
	result := prop.Result{Path: it.Path}
	targets, snaps := [2]replica.Target{t1, t2}, [2]map[string]*scan.Info{snap1, snap2}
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
	absolute := func(target replica.Target, p string, info *scan.Info) string {
		if info != nil && info.ResolvedPath != "" {
			return info.ResolvedPath
		}
		return target.Abs(p)
	}
	sourceAbs := absolute(targets[src], live, sourceInfo)
	fromAbs, toAbs := absolute(targets[dst], from, fromInfo), absolute(targets[dst], to, toInfo)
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
		if err := prop.Verify(check.target, check.abs, check.rel, check.info, s.Prop.Scan); err != nil {
			result.Err = err
			return result
		}
	}
	// Keep independent per-replica metadata/inodes from the last common state.
	var previous [2]map[string]*state.Entry
	for side := range previous {
		entries, err := arch.Load(side + 1)
		if err != nil {
			result.Err = err
			return result
		}
		previous[side] = entries
	}
	if err := ensureMoveParents(targets[src], targets[dst], live, to, s); err != nil {
		result.Err = err
		return result
	}
	if pred.Ignored(s.Backup, s.BackupNot, to) && toInfo != nil {
		if err := targets[dst].Backup(targets[dst].Abs(""), to, toAbs, s.BackupOptions); err != nil {
			result.Err = err
			return result
		}
	}
	if s.Prop.CopyOnConflict && it.Direction != it.DefaultDirection {
		if err := preserveConflict(targets[dst], toAbs, toInfo); err != nil {
			result.Err = err
			return result
		}
	}
	logger := trace.FromContext(ctx)
	if logger != nil {
		root := targets[dst].Abs("")
		if !replica.IsLocal(targets[dst]) {
			root = replica.ArchiveRoot(targets[dst], "")
		}
		if err := logger.Log(fmt.Sprintf("[BGN] Moving/renaming file %s --> %s on %s\n", from, to, root)); err != nil {
			result.Err = err
			return result
		}
	}
	if err := prop.CommitReplacement(targets[dst], fromAbs, toAbs, toInfo); err != nil {
		if errors.Is(err, syscall.EXDEV) {
			if logger != nil {
				logger.Debugf("transport", "Attempt to rename across filesystems failed. Falling back to copy + delete.\n")
			}
			result = propagateMoveFallback(ctx, s, t1, t2, it, snap1, snap2, arch)
			if result.OK && logger != nil {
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
	if err := arch.Tx(checkpoint, func(tx *sql.Tx) error {
		for side, entries := range previous {
			oldPath, newPath := plan.old[side], plan.new[side]
			if err := arch.DeleteUnder(tx, side+1, newPath); err != nil {
				return err
			}
			if plan.reverting {
				continue
			}
			if err := arch.DeleteUnder(tx, side+1, oldPath); err != nil {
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
				cp.Desc.TimeSynced = cp.Desc.TimeSynced && s.PS.Times
				if err := arch.PutEntry(tx, &cp); err != nil {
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
	if !plan.reverting && s.Case == core.CaseUnicodeInsensitive {
		// Source moveLocal normalizes the new physical basename, but setProp
		// still translates the original global spelling. For an NFD basename
		// this lookup fails after the rename; retain the completed history.
		rawNew := it.Move.Other.Path
		if it.Content(it.Move.Side).Status == core.MovedIn {
			rawNew = it.Path
		}
		propertyAbs = filepath.Join(filepath.Dir(toAbs), path.Base(rawNew))
	}
	post, err := prop.SetProps(targets[dst], propertyAbs, to, sourceInfo.Desc, s.Prop, fromInfo)
	if err != nil {
		result.Err = err
		return result
	}
	if err := stashCurrent(s, targets[src], sourceAbs, live); err != nil {
		result.Err = err
		return result
	}
	if err := stashCurrent(s, targets[dst], toAbs, to); err != nil {
		result.Err = err
		return result
	}
	if err := arch.Tx(checkpoint, func(tx *sql.Tx) error {
		if err := arch.PutEntry(tx, entryFor(s, src+1, live, sourceInfo, sourceInfo.Fp)); err != nil {
			return err
		}
		return arch.PutEntry(tx, entryFor(s, dst+1, to, post, sourceInfo.Fp))
	}); err != nil {
		result.Err = err
		return result
	}
	if logger != nil {
		if err := logger.Log("[END] Moving/renaming file " + from + "\n"); err != nil {
			result.Err = err
			return result
		}
	}
	result.OK = true
	return result
}

func ensureMoveParents(source, destination replica.Target, live, to string, s *Settings) error {
	parent := path.Dir(to)
	if parent == "." || parent == "" {
		return nil
	}
	if _, err := destination.Lstat(destination.Abs(parent)); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := ensureMoveParents(source, destination, path.Dir(live), parent, s); err != nil {
		return err
	}
	sourceParent := source.Abs(path.Dir(live))
	info, err := source.Lstat(sourceParent)
	if err != nil {
		return err
	}
	info.Desc = s.PS.StripIdentities(info.Desc)
	if s.PS.Xattrs {
		info.Desc.Xattrs, err = source.ReadXattrs(sourceParent, s.Xattrs.Specs)
		if err != nil {
			return err
		}
	}
	abs := filepath.Dir(destination.Abs(to))
	if _, err := destination.Mkdir(abs, os.FileMode(info.Desc.Perm)); err != nil {
		return err
	}
	options := &replica.PropOpts{PS: s.PS, DontChmod: s.Prop.DontChmod, Xattrs: s.Xattrs}
	options.PS.Times = false
	_, err = destination.SetProps(abs, info.Desc, options)
	return err
}

// moveFallback in transport.ml executes two ordinary actions, retaining one
// UI decision/audit row. Each successful subaction checkpoints its own history.
func propagateMoveFallback(ctx context.Context, s *Settings, t1, t2 replica.Target, it core.ReconItem,
	snap1, snap2 map[string]*scan.Info, arch *state.Archive,
) prop.Result {
	result := prop.Result{Path: it.Path}
	side := 1
	if it.Direction == core.Replica2ToReplica1 {
		side = 2
	}
	primary, other := it.WithoutMove(), it.Move.Other
	rows := []core.ReconItem{primary, other}
	if it.Content(side).Status == core.MovedOut || it.Content(3-side).Status == core.MovedIn {
		rows[0], rows[1] = rows[1], rows[0]
	}
	logger := trace.FromContext(ctx)
	for _, row := range rows {
		row.Direction = it.Direction
		row.DefaultDirection = it.DefaultDirection
		begin, end := actionMessages(row, t1, t2)
		if logger != nil && begin != "" {
			if err := logger.Log(begin); err != nil {
				result.Err = err
				return result
			}
		}
		r := propagatePlainItem(ctx, s, t1, t2, row, snap1, snap2, arch)
		if !r.OK {
			result.Err, result.Skipped = r.Err, r.Skipped
			return result
		}
		if logger != nil && end != "" {
			if err := logger.Log(end); err != nil {
				result.Err = err
				return result
			}
		}
	}
	result.OK = true
	return result
}
