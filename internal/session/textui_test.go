package session

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/terminal"
)

func TestDecisionLineReplicaColumns(t *testing.T) {
	absent := core.ReplicaContent{Typ: core.Absent, Status: core.Unchanged}
	created := core.ReplicaContent{Typ: core.File, Status: core.Created}
	unchanged := core.ReplicaContent{Typ: core.File, Status: core.Unchanged}
	deleted := core.ReplicaContent{Typ: core.Absent, Status: core.Deleted}
	for _, tc := range []struct {
		name          string
		left, right   core.ReplicaContent
		direction     core.Direction
		problem, want string
	}{
		{"new-right", absent, created, core.Replica2ToReplica1, "", "         <---- new file   example.txt  "},
		{"new-left", created, absent, core.Replica1ToReplica2, "", "new file ---->            example.txt  "},
		{"deleted-left", deleted, unchanged, core.Replica1ToReplica2, "", "deleted  ---->            example.txt  "},
		{"deleted-right", unchanged, deleted, core.Replica2ToReplica1, "", "         <---- deleted    example.txt  "},
		{"empty-columns", absent, absent, core.Conflict, "", "         <-?->            example.txt  "},
		{"error", absent, created, core.Conflict, "scan failed", "         error            example.txt  "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			it := core.ReconItem{Path: "example.txt", Rc1: tc.left, Rc2: tc.right, Direction: tc.direction, DefaultDirection: tc.direction, Problem: tc.problem}
			if got := (&syncRun{foundArchive: true}).decisionLine(it); got != tc.want {
				t.Fatalf("decisionLine = %q, want %q", got, tc.want)
			}
		})
	}
}

// "]" and "[" resolve by modification time as recon.ml setDirection does: a
// moved-out side is judged by its new name's version, and times equal as
// floating-point seconds (Props.time) select nothing.
func TestNewerOlderKeysFollowReconSetDirection(t *testing.T) {
	file := func(status core.Status, mtime int64) core.ReplicaContent {
		return core.ReplicaContent{Typ: core.File, Status: status, Desc: core.Props{Mtime: mtime}}
	}
	moved := core.ReconItem{Path: "old", Rc1: file(core.MovedOut, 1e18), Rc2: file(core.Modified, 2e18)}
	moved.Move = &core.Move{Side: 1, Other: core.ReconItem{Path: "new", Rc1: file(core.Created, 3e18), Rc2: core.ReplicaContent{Typ: core.Absent}}}
	for _, tc := range []struct {
		name, key string
		item      core.ReconItem
		want      core.Direction
	}{
		{"moved-newer", "]", moved, core.Replica1ToReplica2},
		{"moved-older", "[", moved, core.Replica2ToReplica1},
		{"same-float-time", "]", core.ReconItem{Path: "f", Rc1: file(core.Modified, 1e18), Rc2: file(core.Modified, 1e18+1)}, core.Conflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.item.Direction, tc.item.DefaultDirection = core.Conflict, core.Conflict
			ui := terminal.NewInput(strings.NewReader(tc.key + "\ny\n"))
			ui.Open(context.Background(), io.Discard, false)
			r := &syncRun{Settings: &Settings{Silent: true, Terse: true}, ui: ui, out: io.Discard}
			items, err := r.reconcile(context.Background(), []core.ReconItem{tc.item}, &sortOrder{})
			if err != nil {
				t.Fatal(err)
			}
			if items[0].Direction != tc.want {
				t.Fatalf("direction %v, want %v", items[0].Direction, tc.want)
			}
		})
	}
}

func TestDisplayPathNamesMoveTarget(t *testing.T) {
	it := core.ReconItem{Path: "old", Rc1: core.ReplicaContent{Typ: core.File, Status: core.MovedOut}, Rc2: core.ReplicaContent{Typ: core.File, Status: core.Unchanged}}
	it.Move = &core.Move{Side: 1, Other: core.ReconItem{Path: "new", Rc1: core.ReplicaContent{Typ: core.File, Status: core.Created}, Rc2: core.ReplicaContent{Typ: core.Absent}}}
	if got := displayPath(it); got != "old (--> new name: new)" {
		t.Fatalf("displayPath = %q", got)
	}
}
