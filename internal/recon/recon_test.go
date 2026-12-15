package recon

import (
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
