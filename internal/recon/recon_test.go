package recon

import (
	"slices"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
)

func TestReconcileRootPreferences(t *testing.T) {
	roots := Roots{Root1: "/data/left", Root2: "/data/right"}
	file := func(fp byte, mtime int64) map[string]*core.UpdateItem {
		return map[string]*core.UpdateItem{"f": {Kind: core.Updated, Prev: core.PrevNew, New: core.Content{
			Typ: core.File, Change: core.ContentsUpdated, Fp: core.Fingerprint{fp}, Desc: core.Props{Mtime: mtime, Size: 1},
		}}}
	}
	for _, tc := range []struct {
		prefer, force string
		want          core.Direction
	}{
		{"", "", core.Conflict},
		{"/data/left", "", core.Replica1ToReplica2},
		{"right", "", core.Replica2ToReplica1},
		{"newer", "", core.Replica2ToReplica1},
		{"older", "", core.Replica1ToReplica2},
		{"", "left", core.Replica1ToReplica2},
	} {
		out := Reconcile(file(1, 1e9), file(2, 2e9), &Options{Prefer: tc.prefer, Force: tc.force, Root: roots, MaxSizeThreshold: -1})
		if out.Err != nil || len(out.Items) != 1 || out.Items[0].Direction != tc.want {
			t.Errorf("prefer=%q force=%q: %+v", tc.prefer, tc.force, out)
		}
	}

	deleted := map[string]*core.UpdateItem{"g": {Kind: core.Updated, Prev: core.PrevFile, New: core.Content{Typ: core.Absent}}}
	out := Reconcile(deleted, nil, &Options{NoDeletion: []string{"/data/right"}, Root: roots, MaxSizeThreshold: -1})
	if len(out.Items) != 1 || out.Items[0].Direction != core.Conflict || out.Items[0].Reason != "would delete a file with nodeletion or nodeletionpartial set" {
		t.Errorf("nodeletion did not cancel: %+v", out.Items)
	}

	if err := ValidateOptions(&Options{Prefer: "/data", Root: roots}); err == nil {
		t.Error("a spec matching both roots was accepted")
	}
}

// An item covers its descendants, compared as the case mode compares names,
// and nothing that merely shares its spelling as a prefix.
func TestReconcileCoversDescendants(t *testing.T) {
	created := func(typ core.Type) *core.UpdateItem {
		return &core.UpdateItem{Kind: core.Updated, Prev: core.PrevNew, New: core.Content{Typ: typ, Fp: core.Fingerprint{1}}}
	}
	updates := map[string]*core.UpdateItem{
		"d": created(core.Dir), "d/x/y": created(core.File), "D/z": created(core.File),
		"d-x": created(core.File), "dd/f": created(core.File),
	}
	for _, tc := range []struct {
		mode core.CaseMode
		want []string
	}{
		{core.CaseSensitive, []string{"D/z", "d", "d-x", "dd/f"}},
		{core.CaseInsensitive, []string{"d", "d-x", "dd/f"}},
	} {
		out := Reconcile(updates, nil, &Options{Case: tc.mode, MaxSizeThreshold: -1})
		var got []string
		for _, it := range out.Items {
			got = append(got, it.Path)
		}
		slices.Sort(got)
		if out.Err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("case mode %v: items %q, want %q (%v)", tc.mode, got, tc.want, out.Err)
		}
	}
}
