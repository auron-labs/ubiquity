// Package reconciles pairs of per-replica update items into recon items
// with directions and conflicts — a flat-path port of src/recon.ml.
//
// The reference works on a recursive updateItem tree and, at each node,
// either emits a single covering item (create/delete/conflict) or
// recurses into children (Dir vs Dir with PrevDir prev state). Here the
// update maps are flat (path -> UpdateItem) and the walk is top-down;
// "covering" ancestors suppress descendant items the same way.
package recon

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/pred"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/state"
)

// Roots supplies root matching for force/prefer specs.
type Roots struct {
	Raw1, Raw2   string // exact user-facing root spellings
	Root1, Root2 string // canonical root strings
	Host1, Host2 string // remote hostnames ("" for local)
}

// Options are the resolved preferences reconciliation depends on.
type Options struct {
	Snapshot1, Snapshot2 map[string]*scan.Info
	Archive1, Archive2   map[string]*state.Entry
	Moves                bool
	Context              context.Context
	PS                   scan.PropsSync
	Atomic               *pred.Matcher
	Merge                *pred.Matcher // PATHSPEC -> merge cmd
	Force                string
	Prefer               string
	ForcePartial         *pred.Matcher // PATHSPEC -> root spec
	PreferPartial        *pred.Matcher
	NoDeletion           []string
	NoUpdate             []string
	NoCreation           []string
	NoDeletionPartial    *pred.Matcher // PATHSPEC -> root spec
	NoUpdatePartial      *pred.Matcher
	NoCreationPartial    *pred.Matcher
	MaxSizeThreshold     int64 // KiB; <0 = unlimited
	IgnoreCase           bool
	Latin1               bool
	Root                 Roots
	// EmptiedBy reports whether path p is now empty-or-absent on the
	// given side (recon.ml dangerousPath / emptied).
	NowEmpty1, NowEmpty2 map[string]bool
}

// Out is the reconcile output.
type Out struct {
	Err            error
	Paths1, Paths2 map[string]string
	Items          []core.ReconItem
	Equal          []string // paths marked equal on both sides (archive update)
}

func isDirUpdateWithPrevDir(ui *core.UpdateItem) bool {
	return ui != nil && ui.Kind == core.Updated &&
		ui.New.Typ == core.Dir && ui.Prev == core.PrevDir
}

func covering(ui *core.UpdateItem) bool {
	// reconcileNoConflict: a Dir update whose prev was a dir only emits
	// its own props item and lets children be handled individually.
	return !isDirUpdateWithPrevDir(ui)
}

func oldType(ui *core.UpdateItem) core.Type {
	switch ui.Prev {
	case core.PrevFile:
		return core.File
	case core.PrevDir:
		return core.Dir
	case core.PrevSymlink:
		return core.Symlink
	}
	return core.Absent
}

// replicaContent maps an update item to its display/decision record
// (recon.ml update2replicaContent). conflictCtx mirrors the `conflict`
// argument: inside a conflicting subtree an otherwise-unchanged dir
// shows as Modified.
func replicaContent(ui *core.UpdateItem, conflictCtx bool) core.ReplicaContent {
	if ui == nil || ui.Kind == core.NoUpdates {
		return core.ReplicaContent{Status: core.Unchanged}
	}
	ot := oldType(ui)
	c := ui.New
	switch c.Typ {
	case core.Absent:
		return core.ReplicaContent{Typ: core.Absent, Status: core.Deleted, Desc: ui.PrevDesc, UI: ui}
	case core.File:
		st := core.Modified
		if c.Change == core.ContentsSame {
			st = core.PropsChanged
		} else if ot != core.File {
			st = core.Created
		}
		return core.ReplicaContent{Typ: core.File, Status: st, Desc: c.Desc, Size: c.Desc.Size, UI: ui}
	case core.Symlink:
		st := core.Modified
		if ot != core.Symlink {
			st = core.Created
		}
		return core.ReplicaContent{Typ: core.Symlink, Status: st, UI: ui}
	case core.Dir:
		st := core.Unchanged
		switch {
		case ot != core.Dir:
			st = core.Created
		case c.PermChg == core.PropsUpdated:
			st = core.PropsChanged
		case conflictCtx:
			st = core.Modified
		}
		return core.ReplicaContent{Typ: core.Dir, Status: st, Desc: c.Desc, UI: ui}
	}
	return core.ReplicaContent{UI: ui}
}

// unchangedSideContent synthesizes the non-updated side's replicaContent
// from the updated side's prev state (recon.ml describeUpdate).
func unchangedSideContent(ui *core.UpdateItem) core.ReplicaContent {
	return core.ReplicaContent{Typ: oldType(ui), Status: core.Unchanged, Desc: ui.PrevDesc}
}

func different(path, reason string, ui1, ui2 *core.UpdateItem, conflict bool) core.ReconItem {
	return core.ReconItem{
		Path:             path,
		Rc1:              replicaContent(ui1, conflict),
		Rc2:              replicaContent(ui2, conflict),
		Direction:        core.Conflict,
		DefaultDirection: core.Conflict,
		Reason:           reason,
	}
}

// oneSided builds the reconItem when only one side updated
// (recon.ml reconcileNoConflict's `different()`).
func oneSided(path string, ui *core.UpdateItem, dir core.Direction) core.ReconItem {
	rcUpd := replicaContent(ui, false)
	rcNot := unchangedSideContent(ui)
	if dir == core.Replica1ToReplica2 {
		return core.ReconItem{Path: path, Rc1: rcUpd, Rc2: rcNot,
			Direction: dir, DefaultDirection: dir}
	}
	return core.ReconItem{Path: path, Rc1: rcNot, Rc2: rcUpd,
		Direction: dir, DefaultDirection: dir}
}

// Reconcile pairs the two update maps into recon items.
// updates1/updates2: path -> UpdateItem for each replica.
// snap1/snap2: the scans (for Empty flags on dirs).
func Reconcile(updates1, updates2 map[string]*core.UpdateItem, opt *Options) *Out {
	out := &Out{}
	if opt.IgnoreCase {
		updates1, updates2, out.Paths1, out.Paths2 = pairCaseInsensitive(updates1, updates2, opt)
	}
	paths := map[string]bool{}
	for p := range updates1 {
		paths[p] = true
	}
	for p := range updates2 {
		paths[p] = true
	}
	sorted := make([]string, 0, len(paths))
	for p := range paths {
		sorted = append(sorted, p)
	}
	sort.Slice(sorted, func(i, j int) bool {
		return core.Compare(sorted[i], sorted[j], opt.IgnoreCase, opt.Latin1) < 0
	})

	var covered []string // ancestor prefixes emitting covering items
	isCovered := func(p string) bool {
		for _, c := range covered {
			if c == "" || p != c && core.UnderFold(p, c, opt.IgnoreCase, opt.Latin1) {
				return true
			}
		}
		return false
	}
	cover := func(p string) { covered = append(covered, p) }

	addProblem := func(p, msg string, ui1, ui2 *core.UpdateItem) {
		ri := core.ReconItem{Path: p, Problem: msg}
		// Errors may coexist with an update on the other side.
		_ = ui1
		_ = ui2
		out.Items = append(out.Items, ri)
		if coveringForErr(ui1) || coveringForErr(ui2) {
			cover(p)
		}
	}
	_ = addProblem

	for _, p := range sorted {
		if isCovered(p) {
			continue
		}
		ui1 := updates1[p]
		ui2 := updates2[p]
		if ui1 == nil && ui2 == nil {
			continue
		}
		// Error propagation (recon.ml propagateErrors/skipIgnored).
		if ui1 != nil && ui1.Kind == core.UIError {
			out.Items = append(out.Items, core.ReconItem{Path: p, Problem: "[root 1]: " + ui1.Err})
			cover(p)
			continue
		}
		if ui2 != nil && ui2.Kind == core.UIError {
			out.Items = append(out.Items, core.ReconItem{Path: p, Problem: "[root 2]: " + ui2.Err})
			cover(p)
			continue
		}
		if ui1 == nil {
			// only replica 2 updated
			if isDirUpdateWithPrevDir(ui2) {
				if ui2.New.PermChg == core.PropsUpdated {
					out.Items = append(out.Items, oneSided(p, ui2, core.Replica2ToReplica1))
				}
			} else {
				out.Items = append(out.Items, oneSided(p, ui2, core.Replica2ToReplica1))
				cover(p)
			}
			continue
		}
		if ui2 == nil {
			if isDirUpdateWithPrevDir(ui1) {
				if ui1.New.PermChg == core.PropsUpdated {
					out.Items = append(out.Items, oneSided(p, ui1, core.Replica1ToReplica2))
				}
			} else {
				out.Items = append(out.Items, oneSided(p, ui1, core.Replica1ToReplica2))
				cover(p)
			}
			continue
		}
		// Both sides have update items.
		c1, c2 := ui1.New, ui2.New
		if c1.Typ == core.Absent && c2.Typ == core.Absent {
			out.Equal = append(out.Equal, p) // markEqual: drop both archives
			continue
		}
		if c1.Typ == core.Dir && c2.Typ == core.Dir {
			if opt.Atomic != nil && opt.Atomic.Test(p) {
				it := different(p, "atomic directory", ui1, ui2, true)
				out.Items = append(out.Items, it)
				cover(p)
				continue
			}
			if c1.PermChg == core.PropsSame && c2.PermChg == core.PropsSame {
				continue // children handled independently
			}
			if opt.PS.SimilarDir(c1.Desc, c2.Desc) {
				out.Equal = append(out.Equal, p)
				continue
			}
			var dir core.Direction
			var reason string
			switch {
			case c1.PermChg == core.PropsSame:
				dir = core.Replica2ToReplica1
			case c2.PermChg == core.PropsSame:
				dir = core.Replica1ToReplica2
			default:
				dir = core.Conflict
				reason = "properties changed on both sides"
			}
			it := core.ReconItem{Path: p,
				Rc1: replicaContent(ui1, true), Rc2: replicaContent(ui2, true),
				Direction: dir, DefaultDirection: dir, Reason: reason}
			out.Items = append(out.Items, it)
			continue // children still handled individually
		}
		// All remaining cases emit one covering item.
		switch {
		case c1.Typ == core.File && c2.Typ == core.File:
			sameDig := c1.Fp == c2.Fp && c1.Pseudo == c2.Pseudo && c1.Fp != core.ZeroFp
			switch {
			case c1.Change == core.ContentsUpdated && c2.Change == core.ContentsUpdated && sameDig:
				if opt.PS.Similar(c1.Desc, c2.Desc) {
					out.Equal = append(out.Equal, p)
				} else {
					out.Items = append(out.Items, different(p, "properties changed on both sides", ui1, ui2, true))
				}
			case c1.Change == core.ContentsSame && c2.Change == core.ContentsSame:
				if opt.PS.Similar(c1.Desc, c2.Desc) {
					out.Equal = append(out.Equal, p)
				} else {
					out.Items = append(out.Items, different(p, "properties changed on both sides", ui1, ui2, true))
				}
			case c1.Change == core.ContentsUpdated && c2.Change == core.ContentsUpdated &&
				opt.Merge != nil && opt.Merge.Test(p):
				it := core.ReconItem{Path: p,
					Rc1: replicaContent(ui1, true), Rc2: replicaContent(ui2, true),
					Direction: core.MergeDir, DefaultDirection: core.MergeDir}
				out.Items = append(out.Items, it)
			default:
				out.Items = append(out.Items, different(p, "contents changed on both sides", ui1, ui2, true))
			}
		case c1.Typ == core.Symlink && c2.Typ == core.Symlink:
			if c1.LinkText == c2.LinkText {
				out.Equal = append(out.Equal, p)
			} else {
				out.Items = append(out.Items, different(p, "symbolic links changed on both sides", ui1, ui2, true))
			}
		default:
			out.Items = append(out.Items, different(p, "conflicting updates", ui1, ui2, true))
		}
		cover(p)
	}

	for i := range out.Items {
		out.Items[i].Path1 = out.Path(1, out.Items[i].Path)
		out.Items[i].Path2 = out.Path(2, out.Items[i].Path)
	}
	if opt.Moves {
		out.Items = detectMoves(out.Items, opt)
	}
	// Direction overrides: force/prefer then partials, then cancels.
	out.Err = applyOverrides(out.Items, opt)
	return out
}

func coveringForErr(ui *core.UpdateItem) bool { return covering(ui) }

// applyOverrides implements recon.ml overrideReconcilerChoices +
// filterRis (cancellation via nodeletion/noupdate/nocreation/size).
func applyOverrides(items []core.ReconItem, opt *Options) error {
	for i := range items {
		ri := &items[i]
		if ri.Problem != "" {
			continue
		}
		// force then prefer (globals before partials; partial wins).
		if opt.Force != "" {
			setDirection(ri, root2direction(opt.Force, opt.Root), true)
		} else if opt.Prefer != "" {
			setDirection(ri, root2direction(opt.Prefer, opt.Root), false)
		}
		partial, force := opt.ForcePartial, true
		if !partial.Test(ri.Path) {
			partial, force = opt.PreferPartial, false
		}
		if partial.Test(ri.Path) {
			v, ok := partial.Assoc(ri.Path)
			if !ok {
				return fmt.Errorf("partial direction pattern has no associated value for %q", ri.Path)
			}
			setDirection(ri, root2direction(v, opt.Root), force)
		}
		// Cancellation runs after direction resolution and demotes
		// the item back to a conflict (recon.ml:348-378).
		if ri.Direction == core.Replica1ToReplica2 || ri.Direction == core.Replica2ToReplica1 {
			if reason := shouldCancel(ri, opt); reason != "" {
				ri.Direction = core.Conflict
				ri.Reason = reason
			}
		}
	}
	return nil
}

// setDirection ports recon.ml setDirection: force overrides everything;
// prefer only applies when the default direction is a conflict.
func setDirection(ri *core.ReconItem, dir int, force bool) {
	if ri.Direction == core.MergeDir && !force {
		// merge stays unless forced (simplified: merge requires
		// shouldMerge on this path; checked by caller)
	}
	isConflictDefault := ri.DefaultDirection == core.Conflict
	if !force && !isConflictDefault {
		return
	}
	const (
		dNone = iota
		dR1toR2
		dR2toR1
		dOlder
		dNewer
		dMerge
	)
	switch dir {
	case dR1toR2:
		ri.Direction = core.Replica1ToReplica2
	case dR2toR1:
		ri.Direction = core.Replica2ToReplica1
	case dMerge:
		// only when merge configured for path — handled via preferpartial
	case dOlder, dNewer:
		r1, r2 := ri.Rc1, ri.Rc2
		if ri.Move != nil {
			if r1.Status == core.MovedOut {
				r1 = ri.Move.Other.Rc1
			}
			if r2.Status == core.MovedOut {
				r2 = ri.Move.Other.Rc2
			}
		}
		switch {
		case r1.Status == core.Deleted:
			if isConflictDefault {
				ri.Direction = core.Replica2ToReplica1
			}
		case r2.Status == core.Deleted:
			if isConflictDefault {
				ri.Direction = core.Replica1ToReplica2
			}
		default:
			comp := core.FloatTime(r1.Desc.Mtime) - core.FloatTime(r2.Desc.Mtime)
			if comp != 0 {
				if dir == dNewer {
					comp = -comp
				}
				if comp < 0 {
					ri.Direction = core.Replica1ToReplica2
				} else {
					ri.Direction = core.Replica2ToReplica1
				}
			}
		}
	}
}

// root2direction maps a root spec to a direction constant
// (recon.ml root2direction; local prefix/suffix matching).
func root2direction(spec string, r Roots) int {
	const (
		dNone = iota
		dR1toR2
		dR2toR1
		dOlder
		dNewer
		dMerge
	)
	switch spec {
	case "older":
		return dOlder
	case "newer":
		return dNewer
	case "":
		return dNone
	}
	if spec == r.Root1 || spec == r.Raw1 {
		return dR1toR2
	}
	if spec == r.Root2 || spec == r.Raw2 {
		return dR2toR1
	}
	m1 := strings.HasPrefix(r.Root1, spec) || strings.HasSuffix(r.Root1, spec) ||
		(r.Raw1 != "" && (strings.HasPrefix(r.Raw1, spec) || strings.HasSuffix(r.Raw1, spec))) ||
		(r.Host1 != "" && strings.HasPrefix(r.Host1, spec))
	m2 := strings.HasPrefix(r.Root2, spec) || strings.HasSuffix(r.Root2, spec) ||
		(r.Raw2 != "" && (strings.HasPrefix(r.Raw2, spec) || strings.HasSuffix(r.Raw2, spec))) ||
		(r.Host2 != "" && strings.HasPrefix(r.Host2, spec))
	switch {
	case m1 && !m2:
		return dR1toR2
	case m2 && !m1:
		return dR2toR1
	default:
		return dNone // ambiguous specs are fatal in Unison; caller validates
	}
}

// shouldCancel implements recon.ml filterRis/shouldCancel.
func shouldCancel(ri *core.ReconItem, opt *Options) string {
	var src, dst core.ReplicaContent
	var dstRoot string
	if ri.Direction == core.Replica1ToReplica2 {
		src, dst = ri.Rc1, ri.Rc2
		dstRoot = opt.Root.Root2
	} else {
		src, dst = ri.Rc2, ri.Rc1
		dstRoot = opt.Root.Root1
	}
	// actionKind: same typ->UPDATE; dst ABSENT->CREATION; else DELETION.
	var kind string
	switch {
	case src.Typ == dst.Typ:
		kind = "update"
	case dst.Typ == core.Absent:
		kind = "creation"
	default:
		kind = "deletion"
	}
	rootSpecMatch := func(specs []string, root string) bool {
		for _, s := range specs {
			if matchesRoot(s, root, opt) {
				return true
			}
		}
		return false
	}
	// recon.ml compares property lengths: directories have length 0, links a dummy -1.
	length := src.Desc.Size
	if src.Typ == core.Dir {
		length = 0
	} else if src.Typ == core.Symlink || src.Typ == core.Absent {
		length = -1
	}
	sizeLimited := opt.MaxSizeThreshold >= 0 && length >= opt.MaxSizeThreshold*1000
	switch kind {
	case "update":
		if rootSpecMatch(opt.NoUpdate, dstRoot) ||
			(opt.NoUpdatePartial != nil && partialMatch(opt.NoUpdatePartial, ri.Path, dstRoot, opt)) {
			return fmt.Sprintf("update of %s not allowed", ri.Path)
		}
		if sizeLimited {
			return fmt.Sprintf("file size (%d bytes) exceeds maxsizethreshold", length)
		}
	case "deletion":
		// recon.ml:341 — noupdate is tested for deletions first.
		if rootSpecMatch(opt.NoUpdate, dstRoot) ||
			(opt.NoUpdatePartial != nil && partialMatch(opt.NoUpdatePartial, ri.Path, dstRoot, opt)) {
			return fmt.Sprintf("would update a file with noupdate or noupdatepartial set")
		}
		if rootSpecMatch(opt.NoDeletion, dstRoot) ||
			(opt.NoDeletionPartial != nil && partialMatch(opt.NoDeletionPartial, ri.Path, dstRoot, opt)) {
			return fmt.Sprintf("deletion of %s not allowed", ri.Path)
		}
	case "creation":
		if rootSpecMatch(opt.NoCreation, dstRoot) ||
			(opt.NoCreationPartial != nil && partialMatch(opt.NoCreationPartial, ri.Path, dstRoot, opt)) {
			return fmt.Sprintf("creation of %s not allowed", ri.Path)
		}
		if sizeLimited {
			return fmt.Sprintf("file size (%d bytes) exceeds maxsizethreshold", length)
		}
	}
	return ""
}

// partialMatch checks "PATHSPEC -> rootspec" lists.
func partialMatch(m *pred.Matcher, path, dstRoot string, opt *Options) bool {
	for _, v := range m.AssocAll(path) {
		if matchesRoot(v, dstRoot, opt) {
			return true
		}
	}
	return false
}

// DangerousPaths implements recon.ml dangerousPath at sync-path
// granularity: for each requested subpath, whether one replica is
// emptied (absent or empty dir) while the other still has content.
// Called on the *requested* paths ("" or `path` entries), not on every
// changed path — a single file deletion is not "dangerous".
func DangerousPaths(subpaths []string, has1, has2 func(string) bool) []string {
	var res []string
	for _, sp := range subpaths {
		if has1(sp) != has2(sp) {
			res = append(res, sp)
		}
	}
	return res
}

// ValidateOptions rejects preferences before scanning or propagating any path.
func ValidateOptions(opt *Options) error {
	check := func(name, value string, explicit bool) error {
		if value == "" {
			return nil
		}
		direction := root2direction(value, opt.Root)
		if direction == 0 {
			return fmt.Errorf("argument to preference %q: %q does not uniquely identify a root", name, value)
		}
		if value == "older" || value == "newer" {
			if explicit {
				return fmt.Errorf("preference %q requires an explicit root, not %q", name, value)
			}
			if value == "older" && !opt.PS.Times {
				return fmt.Errorf("The '%s=older' preference can only be used with 'times=true'", name)
			}
		}
		return nil
	}
	for _, pref := range []struct{ name, value string }{{"force", opt.Force}, {"prefer", opt.Prefer}} {
		if err := check(pref.name, pref.value, false); err != nil {
			return err
		}
	}
	for _, pref := range []struct {
		name     string
		matcher  *pred.Matcher
		explicit bool
	}{
		{"forcepartial", opt.ForcePartial, false}, {"preferpartial", opt.PreferPartial, false},
		{"nodeletionpartial", opt.NoDeletionPartial, true}, {"noupdatepartial", opt.NoUpdatePartial, true}, {"nocreationpartial", opt.NoCreationPartial, true},
	} {
		for _, value := range pref.matcher.Values() {
			if err := check(pref.name, value, pref.explicit); err != nil {
				return err
			}
		}
	}
	for _, pref := range []struct {
		name   string
		values []string
	}{{"nodeletion", opt.NoDeletion}, {"noupdate", opt.NoUpdate}, {"nocreation", opt.NoCreation}} {
		for _, value := range pref.values {
			if err := check(pref.name, value, true); err != nil {
				return err
			}
		}
	}
	return nil
}

func matchesRoot(spec, root string, opt *Options) bool {
	switch root2direction(spec, opt.Root) {
	case 1:
		return root == opt.Root.Root1
	case 2:
		return root == opt.Root.Root2
	}
	return false
}
