// Package recon reconciles pairs of per-replica update items into recon items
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
	"maps"
	"slices"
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
	PS                   core.PropsSync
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
	Case                 core.CaseMode
	Root                 Roots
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

func different(path, reason string, ui1, ui2 *core.UpdateItem) core.ReconItem {
	return core.ReconItem{
		Path:             path,
		Rc1:              replicaContent(ui1, true),
		Rc2:              replicaContent(ui2, true),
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
		return core.ReconItem{
			Path: path, Rc1: rcUpd, Rc2: rcNot,
			Direction: dir, DefaultDirection: dir,
		}
	}
	return core.ReconItem{
		Path: path, Rc1: rcNot, Rc2: rcUpd,
		Direction: dir, DefaultDirection: dir,
	}
}

// Reconcile pairs the two update maps into recon items.
// updates1/updates2: path -> UpdateItem for each replica.
func Reconcile(updates1, updates2 map[string]*core.UpdateItem, opt *Options) *Out {
	out := &Out{}
	if opt.Case != core.CaseSensitive {
		updates1, updates2, out.Paths1, out.Paths2 = pairCaseInsensitive(updates1, updates2, opt)
	}
	all := maps.Clone(updates1)
	maps.Copy(all, updates2)
	sorted := slices.Collect(maps.Keys(all))
	core.SortPaths(sorted, opt.Case)

	covered := map[string]bool{} // folded paths whose items cover everything below
	isCovered := func(p string) bool {
		for dir := opt.Case.Fold(p); ; dir = core.Parent(dir) {
			if covered[dir] {
				return true
			}
			if dir == "" {
				return false
			}
		}
	}
	cover := func(p string) { covered[opt.Case.Fold(p)] = true }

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
		c1, c2 := ui1.New, ui2.New
		if c1.Typ == core.Absent && c2.Typ == core.Absent {
			out.Equal = append(out.Equal, p) // markEqual: drop both archives
			continue
		}
		if c1.Typ == core.Dir && c2.Typ == core.Dir {
			if opt.Atomic != nil && opt.Atomic.Test(p) {
				it := different(p, "atomic directory", ui1, ui2)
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
			it := core.ReconItem{
				Path: p,
				Rc1:  replicaContent(ui1, true), Rc2: replicaContent(ui2, true),
				Direction: dir, DefaultDirection: dir, Reason: reason,
			}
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
					out.Items = append(out.Items, different(p, "properties changed on both sides", ui1, ui2))
				}
			case c1.Change == core.ContentsSame && c2.Change == core.ContentsSame:
				if opt.PS.Similar(c1.Desc, c2.Desc) {
					out.Equal = append(out.Equal, p)
				} else {
					out.Items = append(out.Items, different(p, "properties changed on both sides", ui1, ui2))
				}
			case c1.Change == core.ContentsUpdated && c2.Change == core.ContentsUpdated &&
				opt.Merge != nil && opt.Merge.Test(p):
				it := core.ReconItem{
					Path: p,
					Rc1:  replicaContent(ui1, true), Rc2: replicaContent(ui2, true),
					Direction: core.MergeDir, DefaultDirection: core.MergeDir,
				}
				out.Items = append(out.Items, it)
			default:
				out.Items = append(out.Items, different(p, "contents changed on both sides", ui1, ui2))
			}
		case c1.Typ == core.Symlink && c2.Typ == core.Symlink:
			if c1.LinkText == c2.LinkText {
				out.Equal = append(out.Equal, p)
			} else {
				out.Items = append(out.Items, different(p, "symbolic links changed on both sides", ui1, ui2))
			}
		default:
			out.Items = append(out.Items, different(p, "conflicting updates", ui1, ui2))
		}
		cover(p)
	}

	for i := range out.Items {
		out.Items[i].Path1 = out.Path(1, out.Items[i].Path)
		out.Items[i].Path2 = out.Path(2, out.Items[i].Path)
		aggregateContentSize(&out.Items[i].Rc1, out.Items[i].Path1, opt.Snapshot1, opt.Case)
		aggregateContentSize(&out.Items[i].Rc2, out.Items[i].Path2, opt.Snapshot2, opt.Case)
	}
	if opt.Moves {
		out.Items = detectMoves(out.Items, opt)
	}
	// Direction overrides: force/prefer then partials, then cancels.
	out.Err = applyOverrides(out.Items, opt)
	return out
}

// aggregateContentSize is Common.updateSize: a present directory's size is the
// total size of the file contents below it. Scan snapshots are complete even
// when reconciliation covers the children with this one item.
func aggregateContentSize(rc *core.ReplicaContent, path string, snapshot map[string]*scan.Info, mode core.CaseMode) {
	if rc.Typ != core.Dir || rc.Status == core.Deleted {
		return
	}
	rc.Size = 0
	for p, info := range snapshot {
		if info != nil && info.Typ == core.File && (path == "" || core.UnderFold(p, path, mode)) {
			rc.Size += info.Desc.Size
		}
	}
}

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
		if ri.Propagates() {
			if reason := shouldCancel(ri, opt); reason != "" {
				ri.Direction = core.Conflict
				ri.Reason = reason
			}
		}
	}
	return nil
}

type rootChoice int

const (
	chooseNone rootChoice = iota
	chooseRoot1
	chooseRoot2
	chooseOlder
	chooseNewer
)

// setDirection ports recon.ml setDirection: force overrides everything;
// prefer only applies when the default direction is a conflict.
func setDirection(ri *core.ReconItem, dir rootChoice, force bool) {
	isConflictDefault := ri.DefaultDirection == core.Conflict
	if !force && !isConflictDefault {
		return
	}
	switch dir {
	case chooseRoot1:
		ri.Direction = core.Replica1ToReplica2
	case chooseRoot2:
		ri.Direction = core.Replica2ToReplica1
	case chooseOlder, chooseNewer:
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
				if dir == chooseNewer {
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

// SetDirectionByTime is setDirection with `Newer or `Older, as the text UI
// applies it (uitext.ml setDirectionIfConflict).
func SetDirectionByTime(ri *core.ReconItem, newer, force bool) {
	dir := chooseOlder
	if newer {
		dir = chooseNewer
	}
	setDirection(ri, dir, force)
}

// root2direction maps a root spec to a rootChoice
// (recon.ml root2direction; local prefix/suffix matching).
func root2direction(spec string, r Roots) rootChoice {
	switch spec {
	case "older":
		return chooseOlder
	case "newer":
		return chooseNewer
	case "":
		return chooseNone
	}
	if spec == r.Root1 || spec == r.Raw1 {
		return chooseRoot1
	}
	if spec == r.Root2 || spec == r.Raw2 {
		return chooseRoot2
	}
	m1 := strings.HasPrefix(r.Root1, spec) || strings.HasSuffix(r.Root1, spec) ||
		(r.Raw1 != "" && (strings.HasPrefix(r.Raw1, spec) || strings.HasSuffix(r.Raw1, spec))) ||
		(r.Host1 != "" && strings.HasPrefix(r.Host1, spec))
	m2 := strings.HasPrefix(r.Root2, spec) || strings.HasSuffix(r.Root2, spec) ||
		(r.Raw2 != "" && (strings.HasPrefix(r.Raw2, spec) || strings.HasSuffix(r.Raw2, spec))) ||
		(r.Host2 != "" && strings.HasPrefix(r.Host2, spec))
	switch {
	case m1 && !m2:
		return chooseRoot1
	case m2 && !m1:
		return chooseRoot2
	default:
		return chooseNone // ambiguous specs are fatal in Unison; caller validates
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
	switch src.Typ {
	case core.Dir:
		length = 0
	case core.Symlink, core.Absent:
		length = -1
	}
	sizeLimited := opt.MaxSizeThreshold >= 0 && length >= opt.MaxSizeThreshold*1000
	switch kind {
	case "update":
		if rootSpecMatch(opt.NoUpdate, dstRoot) ||
			(opt.NoUpdatePartial != nil && partialMatch(opt.NoUpdatePartial, ri.Path, dstRoot, opt)) {
			return "would update a file with noupdate or noupdatepartial set"
		}
		if sizeLimited {
			return "would transfer a file of size greater than maxsizethreshold"
		}
	case "deletion":
		// recon.ml:341 — noupdate is tested for deletions first.
		if rootSpecMatch(opt.NoUpdate, dstRoot) ||
			(opt.NoUpdatePartial != nil && partialMatch(opt.NoUpdatePartial, ri.Path, dstRoot, opt)) {
			return "would update a file with noupdate or noupdatepartial set"
		}
		if rootSpecMatch(opt.NoDeletion, dstRoot) ||
			(opt.NoDeletionPartial != nil && partialMatch(opt.NoDeletionPartial, ri.Path, dstRoot, opt)) {
			return "would delete a file with nodeletion or nodeletionpartial set"
		}
	case "creation":
		if rootSpecMatch(opt.NoCreation, dstRoot) ||
			(opt.NoCreationPartial != nil && partialMatch(opt.NoCreationPartial, ri.Path, dstRoot, opt)) {
			return "would create a file with nocreation or nocreationpartial set"
		}
		if sizeLimited {
			return "would transfer a file of size greater than maxsizethreshold"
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
		if root2direction(value, opt.Root) == chooseNone {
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
		{"forcepartial", opt.ForcePartial, false},
		{"preferpartial", opt.PreferPartial, false},
		{"nodeletionpartial", opt.NoDeletionPartial, true},
		{"noupdatepartial", opt.NoUpdatePartial, true},
		{"nocreationpartial", opt.NoCreationPartial, true},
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
	case chooseRoot1:
		return root == opt.Root.Root1
	case chooseRoot2:
		return root == opt.Root.Root2
	}
	return false
}
