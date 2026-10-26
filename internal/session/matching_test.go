package session

import (
	"bytes"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
)

func TestMatchingConditionsTrackCurrentDirections(t *testing.T) {
	var stack selectionStack
	var out bytes.Buffer
	it := core.ReconItem{Direction: core.Conflict, Rc1: core.ReplicaContent{Status: core.Modified}, Rc2: core.ReplicaContent{Status: core.PropsChanged}}
	stack.command("C", &out)
	if !stack.matches(it) {
		t.Fatal("conflict not selected")
	}
	it.Direction = core.Replica1ToReplica2
	if stack.matches(it) {
		t.Fatal("selector cached the old direction")
	}
	stack.command("1", &out)
	stack.command("|", &out)
	if !stack.matches(it) {
		t.Fatal("combined selector lost its operands")
	}
	stack.command("!", &out)
	if stack.matches(it) {
		t.Fatal("inversion did not replace the active predicate")
	}
	stack.command("U", &out)
	stack.command("P", &out)
	if stack.matches(it) {
		t.Fatal("mixed content/property change is not property-only")
	}
	it.Rc1.Status = core.Unchanged
	if !stack.matches(it) {
		t.Fatal("one-sided properties not selected")
	}
	stack.command("D", &out)
	if len(stack) != 0 {
		t.Fatal("pop did not disable the last condition")
	}
}
