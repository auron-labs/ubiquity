package session

import (
	"sort"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/pred"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/state"
)

type sortPreferences struct {
	bySize, newFirst bool
	first, last      *pred.Matcher
}

type sortOrder struct {
	current, defaults sortPreferences
	detections        [2]*scan.Result
	archives          [2]map[string]*state.Entry
	sizes             [2]map[string]int64
}

func newSortOrder(s *Settings, d1, d2 *scan.Result, a1, a2 map[string]*state.Entry) *sortOrder {
	p := sortPreferences{s.Prof.Sortbysize, s.Prof.Sortnewfirst, s.sortFirst, s.sortLast}
	return &sortOrder{current: p, defaults: p, detections: [2]*scan.Result{d1, d2}, archives: [2]map[string]*state.Entry{a1, a2}}
}

func (order *sortOrder) length(it core.ReconItem) int64 {
	if it.Move != nil {
		return it.MoveLength()
	}
	props := func(rc core.ReplicaContent) bool {
		return rc.Status == core.Unchanged || rc.Status == core.PropsChanged
	}
	if it.Problem != "" || props(it.Rc1) && props(it.Rc2) {
		return 0
	}
	side, rc := 0, it.Rc1
	switch it.Direction {
	case core.Replica1ToReplica2:
	case core.Replica2ToReplica1:
		side, rc = 1, it.Rc2
	default:
		return 0
	}
	if rc.Typ == core.File {
		return rc.Desc.Size
	}
	if rc.Typ != core.Dir {
		return 0
	}
	if order.sizes[side] == nil {
		order.sizes[side] = updateSizes(order.detections[side], order.archives[side])
	}
	return order.sizes[side][it.PathFor(side+1)]
}

func (order *sortOrder) sort(items []core.ReconItem, beforeOverrides bool) {
	problem := func(it core.ReconItem) bool { return it.Problem != "" || it.Direction == core.Conflict }
	partial := func(it core.ReconItem) bool { return problem(it) || len(it.Errors1)+len(it.Errors2) > 0 }
	created := func(it core.ReconItem) bool {
		return it.Problem == "" && (it.Rc1.Status == core.Created || it.Rc2.Status == core.Created)
	}
	first := func(it core.ReconItem) bool { return order.current.first.Test(it.PathFor(1)) }
	last := func(it core.ReconItem) bool { return order.current.last.Test(it.PathFor(1)) }
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if beforeOverrides {
			a.Direction, b.Direction = a.DefaultDirection, b.DefaultDirection
		}
		for _, predicate := range []func(core.ReconItem) bool{problem, partial, first} {
			if x, y := predicate(a), predicate(b); x != y {
				return x
			}
		}
		if x, y := last(a), last(b); x != y {
			return !x
		}
		if order.current.newFirst {
			if x, y := created(a), created(b); x != y {
				return x
			}
		}
		if order.current.bySize {
			if x, y := order.length(a), order.length(b); x != y {
				return x < y
			}
		}
		return a.PathFor(1) < b.PathFor(1)
	})
}

// Directory estimates merge archived children with updates, including unchanged
// archived children that were deliberately not scanned (update.ml updateSizeRec).
func updateSizes(detection *scan.Result, archive map[string]*state.Entry) map[string]int64 {
	type node struct {
		path     string
		entry    *state.Entry
		update   *core.UpdateItem
		children []*node
	}
	nodes := map[string]*node{"": {path: ""}}
	var ensure func(string) *node
	ensure = func(path string) *node {
		if n := nodes[path]; n != nil {
			return n
		}
		n := &node{path: path}
		nodes[path] = n
		parent := ensure(core.Parent(path))
		parent.children = append(parent.children, n)
		return n
	}
	for path, entry := range archive {
		ensure(path).entry = entry
	}
	for _, path := range detection.ArchDelete {
		ensure(path).entry = nil
	}
	for path, entry := range detection.ArchFix {
		ensure(path).entry = entry
	}
	for path, update := range detection.Updates {
		ensure(path).update = update
	}
	result := map[string]int64{}
	var sum func(*node) int64
	sum = func(n *node) int64 {
		typ, size := core.Dir, int64(0)
		if n.entry != nil {
			typ, size = n.entry.Typ, n.entry.Desc.Size
		}
		if ui := n.update; ui != nil && ui.Kind != core.NoUpdates {
			if ui.Kind == core.UIError {
				return 0
			}
			typ, size = ui.New.Typ, ui.New.Desc.Size
		}
		if typ == core.Dir {
			size = 0
			for _, child := range n.children {
				size += sum(child)
			}
		} else if typ != core.File {
			size = 0
		}
		result[n.path] = size
		return size
	}
	sum(nodes[""])
	return result
}
