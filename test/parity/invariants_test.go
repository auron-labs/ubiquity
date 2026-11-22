package parity

import (
	"testing"

	"github.com/aaronflorey/unison-rs/internal/testcases"
)

func TestInvariantChecks(t *testing.T) {
	before := [2]map[string]string{{"f": "F|644|old"}, {"f": "F|644|old"}}
	after := [2]map[string]string{{"f": "F|644|new"}, {"f": "F|644|new"}}
	p := &testcases.Invariants{}
	if len(invariantErrors(p, before, after, nil)) != 2 {
		t.Fatal("lost bytes were not detected")
	}
	if errors := invariantErrors(p, before, after, map[string]string{"saved": "F|600|old"}); len(errors) != 0 {
		t.Fatal(errors)
	}
	p.Discard = []string{"f"}
	if errors := invariantErrors(p, before, after, nil); len(errors) != 0 {
		t.Fatal(errors)
	}
	after[1]["ignored/file"] = "F|644|different"
	if len(invariantErrors(p, before, after, nil)) != 1 {
		t.Fatal("divergence not detected")
	}
	p.Ignored = []string{"ignored"}
	if errors := invariantErrors(p, before, after, nil); len(errors) != 0 {
		t.Fatal(errors)
	}
	after[0][".unison.f.abc.unison.tmp"] = "F|600|partial"
	if len(invariantErrors(nil, before, after, nil)) != 1 {
		t.Fatal("leaked temp not detected")
	}
	before[0][".unison.f.abc.unison.tmp"] = "F|600|user file"
	if errors := invariantErrors(nil, before, after, nil); len(errors) != 0 {
		t.Fatal(errors)
	}
}

func TestSyncInvariants(t *testing.T) {
	scenario := Scenario{Name: "independent-invariants", Steps: []Step{
		{Name: "create", Ops: []FileOp{{Op: "write", Path: "f", Data: "old", Side: 1}}, Invariants: &testcases.Invariants{}},
		{Name: "overwrite with backup", Ops: []FileOp{{Op: "write", Path: "f", Data: "new value", Side: 2, Mtime: 1700000010}}, Flags: []string{"-backup", "Name *"}, Invariants: &testcases.Invariants{}},
		{Name: "deliberate deletion", Ops: []FileOp{{Op: "rm", Path: "f", Side: 1}}, Flags: []string{"-confirmbigdel=false"}, Invariants: &testcases.Invariants{Discard: []string{"f"}}},
	}}
	t.Run("local", func(t *testing.T) { Run(t, scenario) })
	t.Run("ssh", func(t *testing.T) { RunSSH(t, scenario) })
}
