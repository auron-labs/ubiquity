package scan

import (
	"maps"
	"path/filepath"
	"slices"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/state"
)

// Result holds one replica's update detection output.
type Result struct {
	// Updates maps path -> detected update (only paths whose state
	// differs from the archive appear here; unchanged paths are absent,
	// matching Unison's NoUpdates handling).
	Updates map[string]*core.UpdateItem
	// ArchFix holds archive rows to write without propagation
	// (mtime/ctime refresh for unchanged files; update.ml optArch).
	ArchFix    map[string]*state.Entry
	ArchDelete []string
	// Snap is the raw scan snapshot (needed by propagation to know
	// destination-side state and by archive writes for copied paths).
	Snap map[string]*Info
}

// Detect compares a scan snapshot (snap, scanErrs from Tree) against the
// archive, producing update items for every changed path (update.ml
// buildUpdate, flat form). arch maps path -> archive entry. Only paths
// under opt.Subpaths are considered.
//
// Detect rewrites snap in place, and Result.Snap is the same map: immutable
// subtrees are replaced by their archived versions, files get the detected
// Fp/Pseudo, and directories get Children. Callers verify later operations
// against this approved snapshot.
func Detect(root string, snap map[string]*Info, scanErrs map[string]error, arch map[string]*state.Entry, opt *Options) *Result {
	r := &Result{
		Updates: map[string]*core.UpdateItem{},
		ArchFix: map[string]*state.Entry{},
		Snap:    snap,
	}
	ps := opt.PS
	subpaths := opt.Subpaths
	if len(subpaths) == 0 {
		subpaths = []string{""}
	}
	scanned := func(p string) bool {
		for _, sp := range subpaths {
			if core.UnderFold(p, sp, opt.Case) {
				return true
			}
		}
		return false
	}
	// links=false skips symlinks, and so everything beneath them, without
	// removing their archive rows (fileinfo.ml shouldIgnore). Only an
	// unscanned path can be one; a path whose scanned parent is missing too
	// shares the parent's answer.
	linkSkipped := map[string]bool{}
	var skippedLink func(string) bool
	skippedLink = func(p string) bool {
		if !opt.LinksOff || snap[p] != nil {
			return false
		}
		skipped, known := linkSkipped[p]
		if !known {
			if parent := core.Parent(p); p != "" && snap[parent] == nil && scanned(parent) {
				skipped = skippedLink(parent)
			} else {
				inf, err := lstatFor(opt, filepath.Join(root, filepath.FromSlash(p)))
				skipped = err == nil && inf.Typ == core.Symlink
			}
			linkSkipped[p] = skipped
		}
		return skipped
	}
	// Archive entries outside the scanned subpaths, or under ignored paths,
	// are preserved untouched (update.ml:1947: ignored paths keep their
	// archive entries).
	inScope := func(p string) bool {
		return scanned(p) && !ignoredPath(opt, p) && !skippedLink(p)
	}
	// Case-only renames retain identity under ignorecase. Migrate the
	// replica's archive spelling without losing its common content version.
	archiveCollisions := map[string]bool{}
	if opt.Case != core.CaseSensitive {
		snapNames, counts := map[string]string{}, map[string]int{}
		for p := range snap {
			k := opt.Case.Fold(p)
			snapNames[k] = p
			counts[k]++
		}
		archCounts := map[string]int{}
		for p := range arch {
			archCounts[opt.Case.Fold(p)]++
		}
		copyArch := make(map[string]*state.Entry, len(arch))
		for old, e := range arch {
			key := opt.Case.Fold(old)
			p, found := snapNames[key]
			if archCounts[key] > 1 {
				archiveCollisions[key] = true
			}
			if found && counts[key] == 1 && archCounts[key] == 1 && p != old && inScope(p) {
				entry := *e
				entry.Path = p
				copyArch[p] = &entry
				r.ArchFix[p] = &entry
				r.ArchDelete = append(r.ArchDelete, old)
			} else {
				copyArch[old] = e
			}
		}
		arch = copyArch
	}
	// update.ml buildUpdateChildren skips an archived child that still
	// exists when its parent matches immutable (unless the parent matches
	// immutablenot). The entire child subtree retains its previous version;
	// additions and deletions of immediate children are still detected.
	immutableRoots := map[string]bool{}
	if opt.Immutable != nil {
		for p := range arch {
			if p == "" || !opt.Immutable.Test(core.Parent(p)) || opt.ImmutableNot.Test(core.Parent(p)) {
				continue
			}
			parentScanned := false
			for _, sp := range subpaths {
				if core.UnderFold(core.Parent(p), sp, opt.Case) {
					parentScanned = true
					break
				}
			}
			if !parentScanned {
				continue
			}
			if snap[p] == nil && scanErrs[p] == nil {
				continue
			}
			if opt.Case.BadEncoding(p) {
				continue
			}
			immutableRoots[p] = true
		}
	}
	immutablePath := func(p string) bool {
		if len(immutableRoots) == 0 {
			return false
		}
		for prefix := p; prefix != ""; prefix = core.Parent(prefix) {
			if immutableRoots[prefix] {
				return true
			}
		}
		return false
	}
	// An immutable subtree represents the archived version, not newly
	// observed contents. Keep that approved version for later destructive
	// verification, including symlink targets and missing/extra descendants.
	if len(immutableRoots) != 0 {
		observed := map[string]*Info{}
		for p, inf := range snap {
			if immutablePath(p) {
				observed[p] = inf
				delete(snap, p)
			}
		}
		for p, entry := range arch {
			if !immutablePath(p) {
				continue
			}
			inf := &Info{Typ: entry.Typ, Desc: entry.Desc, Fp: entry.Fp, Pseudo: entry.Pseudo, Link: entry.Link, PermMask: ps.PermMask}
			if ps.Xattrs && entry.Desc.Xattrs != "" {
				policy := opt.Xattrs.Specs
				inf.XattrPolicy = &policy
			}
			if current := observed[p]; current != nil && current.Typ == entry.Typ {
				inf.Desc, inf.ResolvedPath = current.Desc, current.ResolvedPath
				if entry.Typ != core.Symlink {
					inf.Desc.Perm = current.Desc.Perm&^ps.PermMask | entry.Desc.Perm&ps.PermMask
					if ps.Owner {
						inf.Desc.Uid = entry.Desc.Uid
						inf.Desc.UidName = entry.Desc.UidName
					}
					if ps.Group {
						inf.Desc.Gid = entry.Desc.Gid
						inf.Desc.GidName = entry.Desc.GidName
					}
					if ps.Xattrs {
						inf.Desc.Xattrs = entry.Desc.Xattrs
					}
					if ps.Times && entry.Typ == core.File {
						if !core.SameTime(current.Desc.Mtime, entry.Desc.Mtime, current.Desc.TimeSynced && entry.Desc.TimeSynced) {
							inf.Desc.Mtime = entry.Desc.Mtime
						}
						inf.Desc.TimeSynced = entry.Desc.TimeSynced
					}
				}
			}
			snap[p] = inf
		}
	}
	// Paths under a directory that errored during the scan are out of
	// scope: their state is unknown, so archive rows are preserved and
	// no update items are emitted (update.ml: the dir's scan error is
	// a Problem covering the whole subtree — children are NOT seen as
	// deletions).
	errDirs := map[string]bool{}
	for p := range scanErrs {
		if inf := snap[p]; inf == nil || inf.Typ == core.Dir {
			errDirs[p] = true
		}
	}
	underErrDir := func(p string) bool {
		for e := range errDirs {
			if p != e && core.Under(p, e) {
				return true
			}
		}
		return false
	}
	paths := map[string]bool{}
	for p := range snap {
		if !underErrDir(p) {
			paths[p] = true
		}
	}
	for p := range arch {
		if inScope(p) && !underErrDir(p) {
			paths[p] = true
		}
	}
	for p := range scanErrs {
		paths[p] = true
	}
	sorted := slices.Collect(maps.Keys(paths))
	core.SortPaths(sorted, opt.Case)

	for _, p := range sorted {
		if archiveCollisions[opt.Case.Fold(p)] {
			r.Updates[p] = &core.UpdateItem{Kind: core.UIError, Err: "case-insensitive archive path collision"}
			continue
		}
		if immutablePath(p) {
			continue
		}
		inf, ok := snap[p]
		archE, inArch := arch[p]
		if serr, has := scanErrs[p]; has {
			r.Updates[p] = &core.UpdateItem{Kind: core.UIError, Err: serr.Error()}
			continue
		}
		switch {
		case !ok && !inArch:
		case !ok && inArch:
			r.Updates[p] = &core.UpdateItem{
				Kind:         core.Updated,
				New:          core.Content{Typ: core.Absent},
				Prev:         prevKind(archE),
				PrevDesc:     archE.Desc,
				PrevFp:       archE.Fp,
				PrevStamp:    archE.StampKind,
				PrevStampVal: archE.StampVal,
			}
		case ok && !inArch:
			uc, err := newContent(root, p, inf, opt)
			if err != nil {
				r.Updates[p] = &core.UpdateItem{Kind: core.UIError, Err: err.Error()}
				continue
			}
			r.Updates[p] = &core.UpdateItem{Kind: core.Updated, New: uc, Prev: core.PrevNew}
		default:
			ui, fix := detectChange(root, p, inf, archE, opt)
			if ui != nil {
				r.Updates[p] = ui
			}
			if fix != nil {
				r.ArchFix[p] = fix
			}
		}
		if inf != nil && inf.Typ == core.File {
			if ui := r.Updates[p]; ui != nil && ui.Kind != core.UIError {
				inf.Fp, inf.Pseudo = ui.New.Fp, ui.New.Pseudo
			} else if archE != nil {
				inf.Fp, inf.Pseudo = archE.Fp, archE.Pseudo
			}
		}
	}
	// Keep a tree view of the approved snapshot for recursive verification.
	for _, inf := range snap {
		if inf.Typ == core.Dir {
			inf.Children = make(map[string]*Info)
		}
	}
	for p, inf := range snap {
		if p != "" {
			if parent := snap[core.Parent(p)]; parent != nil && parent.Typ == core.Dir {
				parent.Children[filepath.Base(p)] = inf
			}
		}
	}
	// The flat map must retain directory updates caused by children. Without
	// these ancestors a deletion on the other side would cover independently
	// edited descendants, and atomic-directory reconciliation never runs.
	for p := range r.Updates {
		for parent := core.Parent(p); parent != ""; parent = core.Parent(parent) {
			if _, exists := r.Updates[parent]; exists {
				continue
			}
			inf, old := snap[parent], arch[parent]
			if inf == nil || old == nil || inf.Typ != core.Dir || old.Typ != core.Dir {
				break
			}
			r.Updates[parent] = &core.UpdateItem{
				Kind: core.Updated, Prev: core.PrevDir, PrevDesc: old.Desc,
				New: core.Content{Typ: core.Dir, Desc: inf.Desc, PermChg: core.PropsSame},
			}
		}
	}
	return r
}

func prevKind(e *state.Entry) core.PrevKind {
	switch e.Typ {
	case core.File:
		return core.PrevFile
	case core.Dir:
		return core.PrevDir
	case core.Symlink:
		return core.PrevSymlink
	}
	return core.PrevNew
}

// newContent builds the updateContent for a scanned object, computing
// fingerprints for files (needed for moves/archive).
func newContent(root, rel string, inf *Info, opt *Options) (core.Content, error) {
	c := core.Content{Typ: inf.Typ, Desc: inf.Desc, LinkText: inf.Link}
	switch inf.Typ {
	case core.File:
		if opt.UnsafeNewFiles {
			c.Fp, c.Pseudo = core.PseudoFingerprint(rel, inf.Desc.Size), true
		} else {
			fp, err := fingerprintFor(opt, filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				return c, err
			}
			c.Fp = fp
		}
		c.Change = core.ContentsUpdated
		c.Stamp, c.StampVal = StampFor(inf, opt.IgnoreInodeNumbers)
	case core.Dir:
		c.PermChg = core.PropsUpdated
	}
	return c, nil
}

// detectChange handles paths present in both snapshot and archive
// (update.ml checkContentsChange + dir/symlink cases).
func detectChange(root, p string, inf *Info, archE *state.Entry, opt *Options) (*core.UpdateItem, *state.Entry) {
	// Type change (file<->dir etc.): full update.
	if inf.Typ != archE.Typ {
		uc, err := newContent(root, p, inf, opt)
		if err != nil {
			return &core.UpdateItem{Kind: core.UIError, Err: err.Error()}, nil
		}
		return &core.UpdateItem{
			Kind: core.Updated, New: uc,
			Prev: prevKind(archE), PrevDesc: archE.Desc,
			PrevFp: archE.Fp, PrevStamp: archE.StampKind, PrevStampVal: archE.StampVal,
		}, nil
	}
	switch inf.Typ {
	case core.File:
		return detectFile(root, p, inf, archE, opt)
	case core.Dir:
		same := opt.PS.SimilarDir(inf.Desc, archE.Desc)
		pc := core.PropsSame
		if !same {
			pc = core.PropsUpdated
		}
		// Children handled by their own update items; the dir item is
		// only needed when its props changed. Empty flag set by caller.
		if pc == core.PropsSame {
			// still refresh ctime drift in archive
			if inf.Desc.Ctime != archE.Desc.Ctime {
				fix := *archE
				fix.Desc.Ctime = inf.Desc.Ctime
				fix.Desc.Mtime = inf.Desc.Mtime
				return nil, &fix
			}
			return nil, nil
		}
		return &core.UpdateItem{
			Kind: core.Updated,
			New:  core.Content{Typ: core.Dir, Desc: inf.Desc, PermChg: pc},
			Prev: core.PrevDir, PrevDesc: archE.Desc,
		}, nil
	case core.Symlink:
		if inf.Link == archE.Link {
			return nil, nil
		}
		return &core.UpdateItem{
			Kind: core.Updated,
			New:  core.Content{Typ: core.Symlink, LinkText: inf.Link},
			Prev: core.PrevSymlink, PrevDesc: archE.Desc,
		}, nil
	}
	return nil, nil
}

// detectFile implements checkContentsChange for regular files.
func detectFile(root, p string, inf *Info, archE *state.Entry, opt *Options) (*core.UpdateItem, *state.Entry) {
	clearly := dataClearlyUnchanged(opt, inf, archE)
	if clearly {
		// No fingerprint check needed; only props may differ.
		if opt.PS.Similar(inf.Desc, archE.Desc) {
			// Unchanged: refresh archive time if it drifted.
			if inf.Desc.Mtime != archE.Desc.Mtime || inf.Desc.Ctime != archE.Desc.Ctime {
				fix := *archE
				fix.Desc.Mtime = inf.Desc.Mtime
				fix.Desc.Ctime = inf.Desc.Ctime
				return nil, &fix
			}
			return nil, nil
		}
		return &core.UpdateItem{
			Kind: core.Updated,
			New:  core.Content{Typ: core.File, Desc: inf.Desc, Change: core.ContentsSame, Fp: archE.Fp, Pseudo: archE.Pseudo, Stamp: archE.StampKind, StampVal: archE.StampVal},
			Prev: core.PrevFile, PrevDesc: archE.Desc, PrevFp: archE.Fp,
		}, nil
	}
	fp, err := fingerprintFor(opt, filepath.Join(root, filepath.FromSlash(p)))
	if err != nil {
		return &core.UpdateItem{Kind: core.UIError, Err: err.Error()}, nil
	}
	newStamp, newStampVal := StampFor(inf, opt.IgnoreInodeNumbers)
	if !archE.Pseudo && fp == archE.Fp {
		// Contents match: props check; archive gets refreshed
		// time/stamp (update.ml "Contents match" branch).
		fix := *archE
		fix.Desc.Mtime = inf.Desc.Mtime
		fix.Desc.Ctime = inf.Desc.Ctime
		fix.StampKind, fix.StampVal = newStamp, newStampVal
		if opt.PS.Similar(inf.Desc, archE.Desc) {
			return nil, &fix
		}
		return &core.UpdateItem{
			Kind: core.Updated,
			New:  core.Content{Typ: core.File, Desc: inf.Desc, Change: core.ContentsSame, Fp: fp, Stamp: newStamp, StampVal: newStampVal},
			Prev: core.PrevFile, PrevDesc: archE.Desc, PrevFp: archE.Fp,
		}, &fix
	}
	return &core.UpdateItem{
		Kind: core.Updated,
		New:  core.Content{Typ: core.File, Desc: inf.Desc, Change: core.ContentsUpdated, Fp: fp, Stamp: newStamp, StampVal: newStampVal},
		Prev: core.PrevFile, PrevDesc: archE.Desc, PrevFp: archE.Fp, PrevStamp: archE.StampKind, PrevStampVal: archE.StampVal,
	}, nil
}
