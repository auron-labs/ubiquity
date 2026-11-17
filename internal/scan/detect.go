package scan

import (
	"path/filepath"
	"sort"
	"strings"
	"time"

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

// PropsSync describes which Props fields take part in similarity
// comparisons and get propagated (resolved preferences).
type PropsSync struct {
	Xattrs     bool
	PermMask   uint32
	Times      bool
	Owner      bool
	Group      bool
	NumericIDs bool
}

func (ps PropsSync) StripIdentities(p core.Props) core.Props {
	if !ps.Owner {
		p.Uid, p.UidName = -1, ""
	} else if ps.NumericIDs {
		p.UidName = ""
	}
	if !ps.Group {
		p.Gid, p.GidName = -1, ""
	} else if ps.NumericIDs {
		p.GidName = ""
	}
	return p
}

// similar mirrors Props.similar (props.ml:1374): compare only the parts
// being synced. Time.similar (props.ml:498-508) is true for any pair when
// times are not synced. Otherwise two Synced values match within the +/-1s
// granularity tolerance, two NotSynced values always match, and a Synced
// value never matches a NotSynced one.
func (ps PropsSync) Similar(a, b core.Props) bool {
	if ps.Xattrs && a.Xattrs != b.Xattrs {
		return false
	}
	if (a.Perm^b.Perm)&ps.PermMask != 0 {
		return false
	}
	if ps.Owner && !core.SameIdentity(a.Uid, a.UidName, b.Uid, b.UidName) {
		return false
	}
	if ps.Group && !core.SameIdentity(a.Gid, a.GidName, b.Gid, b.GidName) {
		return false
	}
	if ps.Times && a.TimeSynced != b.TimeSynced ||
		a.TimeSynced && b.TimeSynced && !SameTime(a.Mtime, b.Mtime, true) {
		return false
	}
	return a.Size == b.Size
}

// Detect compares a snapshot against the archive, producing update
// items for every changed path (update.ml buildUpdate, flat form).
// arch maps path -> archive entry. Only paths under subpaths are
// considered (they must equal the scan restriction).
func Detect(root string, subpaths []string, snap map[string]*Info, scanErrs map[string]error, arch map[string]*state.Entry, fastCheck bool, scanStart time.Time, opt *Options, ps PropsSync) *Result {
	r := &Result{
		Updates: map[string]*core.UpdateItem{},
		ArchFix: map[string]*state.Entry{},
		Snap:    snap,
	}
	if len(subpaths) == 0 {
		subpaths = []string{""}
	}
	inScope := func(p string) bool {
		// Archive entries outside the scanned subpaths, or under
		// ignored paths, are preserved untouched (update.ml:1947:
		// ignored paths keep their archive entries).
		for _, sp := range subpaths {
			if core.UnderFold(p, sp, opt.IgnoreCase, opt.Latin1) {
				if ignoredPath(opt, p) {
					return false
				}
				// links=false skips symlinks without removing their
				// archive rows (fileinfo.ml shouldIgnore).
				if opt != nil && opt.LinksOff && isSymlinkNow(root, p) {
					return false
				}
				return true
			}
		}
		return false
	}
	// Case-only renames retain identity under ignorecase. Migrate the
	// replica's archive spelling without losing its common content version.
	archiveCollisions := map[string]bool{}
	if opt.IgnoreCase {
		snapNames, counts := map[string]string{}, map[string]int{}
		for p := range snap {
			k := core.FoldCase(p, opt.Latin1)
			snapNames[k] = p
			counts[k]++
		}
		archCounts := map[string]int{}
		for p := range arch {
			archCounts[core.FoldCase(p, opt.Latin1)]++
		}
		copyArch := make(map[string]*state.Entry, len(arch))
		for old, e := range arch {
			key := core.FoldCase(old, opt.Latin1)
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
				if core.UnderFold(core.Parent(p), sp, opt.IgnoreCase, opt.Latin1) {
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
			if opt.IgnoreCase && !opt.Latin1 && !core.ValidUnicodeFilename(p) {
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
						if !SameTime(current.Desc.Mtime, entry.Desc.Mtime, current.Desc.TimeSynced && entry.Desc.TimeSynced) {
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
	sorted := make([]string, 0, len(paths))
	for p := range paths {
		sorted = append(sorted, p)
	}
	sort.Slice(sorted, func(i, j int) bool {
		return core.Compare(sorted[i], sorted[j], opt.IgnoreCase, opt.Latin1) < 0
	})

	for _, p := range sorted {
		if p == "" && !opt.TrackRoot && scanErrs[p] == nil {
			// The root itself: props changes at the root are not
			// propagated (it exists on both sides by definition);
			// its archive entry is still maintained.
			continue
		}
		if archiveCollisions[core.FoldCase(p, opt.Latin1)] {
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
			// nothing either side
		case !ok && inArch:
			// deleted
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
			// created
			uc, err := newContent(root, p, inf, opt)
			if err != nil {
				r.Updates[p] = &core.UpdateItem{Kind: core.UIError, Err: err.Error()}
				continue
			}
			r.Updates[p] = &core.UpdateItem{Kind: core.Updated, New: uc, Prev: core.PrevNew}
		default:
			// present in both
			ui, fix := detectChange(root, p, inf, archE, fastCheck, scanStart, opt, ps)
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
	// Mark "now empty" dirs (recon.ml emptied flag / dangerousPath):
	// a scanned dir update with no in-scope children.
	for p, ui := range r.Updates {
		if ui.New.Typ != core.Dir {
			continue
		}
		ui.New.Empty = !hasChildInSnap(snap, p)
	}
	return r
}

func hasChildInSnap(snap map[string]*Info, dir string) bool {
	prefix := dir + "/"
	for p := range snap {
		if p != dir && strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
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

func prevFor(infTyp core.Type, archE *state.Entry) core.PrevKind {
	return prevKind(archE)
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
		c.Stamp, c.StampVal = StampFor(inf, opt)
	case core.Dir:
		c.PermChg = core.PropsUpdated
		c.Empty = false // caller may override
	}
	return c, nil
}

// detectChange handles paths present in both snapshot and archive
// (update.ml checkContentsChange + dir/symlink cases).
func detectChange(root, p string, inf *Info, archE *state.Entry, fastCheck bool, scanStart time.Time, opt *Options, ps PropsSync) (*core.UpdateItem, *state.Entry) {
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
		return detectFile(root, p, inf, archE, fastCheck, scanStart, opt, ps)
	case core.Dir:
		same := ps.SimilarDir(inf.Desc, archE.Desc)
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
func detectFile(root, p string, inf *Info, archE *state.Entry, fastCheck bool, scanStart time.Time, opt *Options, ps PropsSync) (*core.UpdateItem, *state.Entry) {
	clearly := DataClearlyUnchanged(fastCheck, scanStart, inf, archE.Desc, archE.StampKind, archE.StampVal)
	if clearly {
		// No fingerprint check needed; only props may differ.
		if ps.Similar(inf.Desc, archE.Desc) {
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
	// Double-check: fingerprint the contents.
	fp, err := fingerprintFor(opt, filepath.Join(root, filepath.FromSlash(p)))
	if err != nil {
		return &core.UpdateItem{Kind: core.UIError, Err: err.Error()}, nil
	}
	newStamp, newStampVal := StampFor(inf, opt)
	if !archE.Pseudo && fp == archE.Fp {
		// Contents match: props check; archive gets refreshed
		// time/stamp (update.ml "Contents match" branch).
		fix := *archE
		fix.Desc.Mtime = inf.Desc.Mtime
		fix.Desc.Ctime = inf.Desc.Ctime
		fix.StampKind, fix.StampVal = newStamp, newStampVal
		if ps.Similar(inf.Desc, archE.Desc) {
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

// SimilarDir compares directory properties; modification times are file-only.
func (ps PropsSync) SimilarDir(a, b core.Props) bool { ps.Times = false; return ps.Similar(a, b) }
