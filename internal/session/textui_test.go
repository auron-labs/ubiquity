package session

import (
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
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
		{"new-right", absent, created, core.Replica2ToReplica1, "", "         <---- new file   example.txt"},
		{"new-left", created, absent, core.Replica1ToReplica2, "", "new file ---->            example.txt"},
		{"deleted-left", deleted, unchanged, core.Replica1ToReplica2, "", "deleted  ---->            example.txt"},
		{"deleted-right", unchanged, deleted, core.Replica2ToReplica1, "", "         <---- deleted    example.txt"},
		{"empty-columns", absent, absent, core.Conflict, "", "         <-?->            example.txt"},
		{"error", absent, created, core.Conflict, "scan failed", "  error: example.txt: scan failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			it := core.ReconItem{Path: "example.txt", Rc1: tc.left, Rc2: tc.right, Direction: tc.direction, DefaultDirection: tc.direction, Problem: tc.problem}
			if got := decisionLine(&Settings{}, it); got != tc.want {
				t.Fatalf("decisionLine = %q, want %q", got, tc.want)
			}
		})
	}
}
