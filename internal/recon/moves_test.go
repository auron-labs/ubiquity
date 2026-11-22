package recon

import (
	"crypto/sha256"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/state"
)

func moveFileFixture() (map[string]*core.UpdateItem, *Options) {
	fp := sha256.Sum256([]byte("foo"))
	props := core.Props{Size: 3, Mtime: 10e9, Inode: 7}
	old := &core.UpdateItem{Kind: core.Updated, New: core.Content{Typ: core.Absent}, Prev: core.PrevFile, PrevDesc: props, PrevFp: fp, PrevStamp: core.StampInode, PrevStampVal: 7}
	newFile := &core.UpdateItem{Kind: core.Updated, New: core.Content{Typ: core.File, Desc: props, Fp: fp, Change: core.ContentsUpdated, Stamp: core.StampInode, StampVal: 7}, Prev: core.PrevNew}
	updates := map[string]*core.UpdateItem{"old": old, "new": newFile}
	opt := &Options{
		Moves: true, MaxSizeThreshold: -1, Root: Roots{Root1: "left", Root2: "right"},
		Snapshot1: map[string]*scan.Info{"new": {Typ: core.File, Desc: props, Fp: fp}},
		Snapshot2: map[string]*scan.Info{"old": {Typ: core.File, Desc: props, Fp: fp}},
		Archive1:  map[string]*state.Entry{"old": {Typ: core.File, Desc: props, Fp: fp}},
		Archive2:  map[string]*state.Entry{"old": {Typ: core.File, Desc: props, Fp: fp}},
	}
	return updates, opt
}

func TestMoveGroupingAndDisabledControl(t *testing.T) {
	u, opt := moveFileFixture()
	out := Reconcile(u, nil, opt)
	if len(out.Items) != 1 {
		t.Fatalf("rows=%+v", out.Items)
	}
	it := out.Items[0]
	if it.Path != "old" || it.Rc1.Status != core.MovedOut || it.Move == nil || it.Move.Other.Path != "new" || it.MoveLength() != 3 {
		t.Fatalf("move=%+v", it)
	}
	if it.DisplayPath() != "old (--> new name: new)" || it.WithoutMove().Rc1.Typ != core.Absent {
		t.Fatalf("move representation=%+v", it)
	}
	opt.Moves = false
	if out := Reconcile(u, nil, opt); len(out.Items) != 2 {
		t.Fatalf("disabled moves changed plan: %+v", out.Items)
	}
}

func TestMoveConflictAnchoringPrecedesOverrides(t *testing.T) {
	u, opt := moveFileFixture()
	other := &core.UpdateItem{Kind: core.Updated, New: core.Content{Typ: core.File, Fp: sha256.Sum256([]byte("bar")), Desc: core.Props{Size: 3}, Change: core.ContentsUpdated}, Prev: core.PrevNew}
	right := map[string]*core.UpdateItem{"new": other}
	opt.Force = "left"
	out := Reconcile(u, right, opt)
	if len(out.Items) != 1 || out.Items[0].Path != "new" || out.Items[0].Rc1.Status != core.MovedIn || out.Items[0].DefaultDirection != core.Conflict || out.Items[0].Direction != core.Replica1ToReplica2 {
		t.Fatalf("conflicting new path not retained: %+v", out.Items)
	}
	changed := *other
	changed.Prev, changed.PrevFp, changed.PrevDesc = core.PrevFile, u["old"].PrevFp, u["old"].PrevDesc
	right["old"] = &changed
	if out := Reconcile(u, right, opt); len(out.Items) != 2 || out.Items[0].Move != nil || out.Items[1].Move != nil {
		t.Fatalf("force must not group two originally conflicting rows: %+v", out.Items)
	}
}

func TestMoveTimeChoiceUsesNewAndOwnedProperties(t *testing.T) {
	u, opt := moveFileFixture()
	u["new"].New.Desc.Mtime = 15e9
	opt.Snapshot1["new"].Desc.Mtime = 15e9
	opt.Snapshot2["old"].Desc.Mtime = 20e9
	opt.Force = "newer"
	out := Reconcile(u, nil, opt)
	if len(out.Items) != 1 || out.Items[0].Direction != core.Replica2ToReplica1 {
		t.Fatalf("new timestamps should select the unchanged right replica: %+v", out.Items)
	}
}

func TestMoveRejectsPseudoAndEmptyCreations(t *testing.T) {
	for _, kind := range []string{"new-pseudo", "old-pseudo", "empty"} {
		t.Run(kind, func(t *testing.T) {
			u, opt := moveFileFixture()
			switch kind {
			case "new-pseudo":
				u["new"].New.Pseudo = true
			case "old-pseudo":
				opt.Archive1["old"].Pseudo = true
			case "empty":
				fp := sha256.Sum256(nil)
				u["new"].New.Desc.Size = 0
				u["new"].New.Fp = fp
				u["old"].PrevFp, u["old"].PrevDesc.Size = fp, 0
			}
			if out := Reconcile(u, nil, opt); len(out.Items) != 2 {
				t.Fatalf("ineligible move grouped: %+v", out.Items)
			}
		})
	}
}

func TestDirectoryMoveIgnoresPropertiesAndUnrelatedUnknownDigests(t *testing.T) {
	fp := sha256.Sum256([]byte("foo"))
	u := map[string]*core.UpdateItem{
		"old":   {Kind: core.Updated, New: core.Content{Typ: core.Absent}, Prev: core.PrevDir},
		"new":   {Kind: core.Updated, New: core.Content{Typ: core.Dir, Desc: core.Props{Perm: 0o700}}, Prev: core.PrevNew},
		"new/f": {Kind: core.Updated, New: core.Content{Typ: core.File, Desc: core.Props{Size: 3, Perm: 0o600}, Fp: fp, Change: core.ContentsUpdated}, Prev: core.PrevNew},
	}
	oldTree := map[string]*state.Entry{"old": {Typ: core.Dir, Desc: core.Props{Perm: 0o755}}, "old/f": {Typ: core.File, Desc: core.Props{Perm: 0o644, Size: 3}, Fp: fp}}
	snapshot := map[string]*scan.Info{"a-zero": {Typ: core.File}, "new": {Typ: core.Dir, Desc: core.Props{Perm: 0o700}}, "new/f": {Typ: core.File, Fp: fp, Desc: core.Props{Size: 3, Perm: 0o600}}}
	opt := &Options{Moves: true, MaxSizeThreshold: -1, Snapshot1: snapshot, Archive1: oldTree, Archive2: oldTree}
	out := Reconcile(u, nil, opt)
	if len(out.Items) != 1 || out.Items[0].Move == nil || out.Items[0].Rc1.Status != core.MovedOut || out.Items[0].Rc1.Size != 3 {
		t.Fatalf("directory move not recognized: %+v", out.Items)
	}
}
