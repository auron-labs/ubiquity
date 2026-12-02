package session

import (
	"slices"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/pred"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/state"
)

func TestSortActionSizesAndPriorities(t *testing.T) {
	first, err := pred.NewMatcher([]string{"Path a-clean"}, core.CaseSensitive)
	if err != nil {
		t.Fatal(err)
	}
	last, err := pred.NewMatcher([]string{"Path y-conflict"}, core.CaseSensitive)
	if err != nil {
		t.Fatal(err)
	}
	file := func(size int64, status core.Status) core.ReplicaContent {
		return core.ReplicaContent{Typ: core.File, Status: status, Desc: core.Props{Size: size}}
	}
	items := []core.ReconItem{
		{Path: "e-reverse", Direction: core.Replica2ToReplica1, Rc1: file(1000, core.Unchanged), Rc2: file(3, core.Modified)},
		{Path: "d-delete", Direction: core.Replica1ToReplica2, Rc1: core.ReplicaContent{Typ: core.Absent, Status: core.Deleted, Desc: core.Props{Size: 500}}},
		{Path: "c-props", Direction: core.Replica1ToReplica2, Rc1: file(500, core.PropsChanged), Rc2: file(500, core.Unchanged)},
		{Path: "b-new", Direction: core.Replica1ToReplica2, Rc1: file(1, core.Created)},
		{Path: "a-clean", Direction: core.Replica1ToReplica2, Rc1: file(100, core.Modified)},
		{Path: "x-partial", Direction: core.Replica1ToReplica2, Errors1: []string{"unreadable child"}},
		{Path: "y-conflict", Direction: core.Conflict},
		{Path: "z-problem", Problem: "permission denied"},
	}
	order := &sortOrder{current: sortPreferences{bySize: true, newFirst: true, first: first, last: last}}
	order.sort(items, false)
	var paths []string
	for _, it := range items {
		paths = append(paths, it.Path)
	}
	if want := []string{"z-problem", "y-conflict", "x-partial", "a-clean", "b-new", "c-props", "d-delete", "e-reverse"}; !slices.Equal(paths, want) {
		t.Fatalf("order=%v want %v", paths, want)
	}
	if order.length(items[5]) != 0 || order.length(items[6]) != 0 || order.length(items[7]) != 3 {
		t.Fatal("sizes must describe the selected action")
	}
}

func TestDirectorySortSizesMergeArchiveAndUpdates(t *testing.T) {
	entry := func(typ core.Type, size int64) *state.Entry {
		return &state.Entry{Typ: typ, Desc: core.Props{Size: size}}
	}
	update := func(typ core.Type, size int64) *core.UpdateItem {
		return &core.UpdateItem{Kind: core.Updated, New: core.Content{Typ: typ, Desc: core.Props{Size: size}}}
	}
	archive := map[string]*state.Entry{
		"d": entry(core.Dir, 0), "d/kept": entry(core.File, 100), "d/change": entry(core.File, 10), "d/gone": entry(core.File, 30),
		"d/bad": entry(core.Dir, 0), "d/bad/hidden": entry(core.File, 999), "to-file": entry(core.Dir, 0), "to-file/old": entry(core.File, 888), "old-case": entry(core.File, 5),
	}
	detection := &scan.Result{Updates: map[string]*core.UpdateItem{
		"d": update(core.Dir, 0), "d/change": update(core.File, 20), "d/gone": update(core.Absent, 0), "d/new": update(core.File, 1), "d/bad": {Kind: core.UIError, Err: "unreadable"}, "to-file": update(core.File, 7),
	}, ArchDelete: []string{"old-case"}, ArchFix: map[string]*state.Entry{"NEW-CASE": entry(core.File, 5)}}
	sizes := updateSizes(detection, archive)
	if sizes["d"] != 121 || sizes["to-file"] != 7 || sizes[""] != 133 || sizes["d/bad/hidden"] != 0 {
		t.Fatalf("sizes=%v", sizes)
	}
}
