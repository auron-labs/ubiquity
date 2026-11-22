package parity

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func moveGroupingScenarios() []Scenario {
	flags := []string{"-moves-experimental", "-confirmbigdel=false"}
	var scenarios []Scenario
	for _, tc := range []struct {
		name, kind string
		items      int
		disabled   bool
	}{
		{"disabled", "file", 2, true},
		{"empty-file", "empty-file", 2, false},
		{"symlink", "symlink", 2, false},
		{"empty-directory", "directory", 2, false},
		{"directory-with-empty-file", "nested-empty", 1, false},
	} {
		init := []FileOp{{Op: "write", Path: "old", Data: "original"}}
		kind, data, path := "file", "original", "new"
		switch tc.kind {
		case "empty-file":
			init[0].Data, data = "", ""
		case "symlink":
			init[0] = FileOp{Op: "symlink", Path: "old", Data: "target"}
			kind, data = "symlink", "target"
		case "directory":
			init[0] = FileOp{Op: "mkdir", Path: "old"}
			kind, data = "directory", ""
		case "nested-empty":
			init[0] = FileOp{Op: "write", Path: "old/f", Data: ""}
			data, path = "", "new/f"
		}
		f := append([]string{}, flags...)
		if tc.disabled {
			f = []string{"-moves-experimental=false", "-confirmbigdel=false"}
		}
		step := Step{
			Name: "candidate eligibility", Flags: f, Ops: []FileOp{{Op: "rename", Path: "old", Data: "new", Side: 1}},
			Expect: Expect{Code: 0, Items: decisionCount(tc.items)},
			Checks: []FileCheck{{Side: 2, Path: "old", Kind: "absent"}, {Side: 2, Path: path, Kind: kind, Data: data}},
		}
		if tc.items == 2 {
			step.Expect.Moves = decisionCount(0)
		}
		scenarios = append(scenarios, Scenario{Name: tc.name, Init: init, Steps: []Step{
			{Name: "archive", Flags: f, Expect: Expect{Code: 0}},
			step,
			{Name: "history after propagation", Flags: f, Expect: Expect{Code: 0, Items: decisionCount(0)}},
		}})
	}
	for _, tc := range []struct {
		name, force                    string
		oldConflict, newConflict, both bool
	}{
		{"hidden-old-override", "old", false, true, false},
		{"hidden-new-override", "new", true, false, false},
		{"both-conflicts-remain-independent", "old", true, true, true},
	} {
		ops := []FileOp{{Op: "rename", Path: "old", Data: "new", Side: 1}}
		if tc.oldConflict {
			ops = append(ops, FileOp{Op: "write", Path: "old", Data: "changed old content", Side: 2})
		}
		if tc.newConflict {
			ops = append(ops, FileOp{Op: "write", Path: "new", Data: "conflicting new content", Side: 2})
		}
		f := append(append([]string{}, flags...), "-forcepartial", "Path "+tc.force+" -> @A")
		items := 1
		oldKind, oldData := "file", "original"
		newKind, newData := "absent", ""
		if tc.oldConflict {
			oldData = "changed old content"
		}
		if tc.newConflict {
			newKind, newData = "file", "conflicting new content"
		}
		if tc.both {
			items, oldKind, oldData = 2, "absent", ""
		}
		scenarios = append(scenarios, Scenario{Name: tc.name, Init: []FileOp{{Op: "write", Path: "old", Data: "original"}}, Steps: []Step{
			{Name: "archive", Flags: flags, Expect: Expect{Code: 0}},
			{
				Name: "override applies to retained conflict only", Flags: f, Ops: ops, Expect: Expect{Code: 1, Items: decisionCount(items), Moves: decisionCount(0)},
				Checks: []FileCheck{{Side: 2, Path: "old", Kind: oldKind, Data: oldData}, {Side: 2, Path: "new", Kind: newKind, Data: newData}},
			},
			{Name: "reload unresolved history", Flags: f, Expect: Expect{Code: 1, Items: decisionCount(1), Moves: decisionCount(0)}},
		}})
	}
	return scenarios
}

func TestMoveGrouping(t *testing.T) {
	for _, s := range moveGroupingScenarios() {
		t.Run(s.Name, func(t *testing.T) { Run(t, s) })
	}
}

func TestSSHMoveGrouping(t *testing.T) {
	for _, s := range moveGroupingScenarios() {
		t.Run(s.Name, func(t *testing.T) { RunSSH(t, s) })
	}
}

func TestTerminalMoveDiff(t *testing.T) {
	for _, dumb := range []string{"true", "false"} {
		for _, side := range []string{"left", "right"} {
			for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
				t.Run(dumb+"/"+side+"/"+engine.name, func(t *testing.T) {
					a, b, state := terminalFixture(t, engine.bin)
					moved, otherContent := a, "right changed differently"
					if side == "right" {
						moved, otherContent = b, "left changed"
					}
					must(t, os.WriteFile(filepath.Join(moved, "f"), []byte("original"), 0o644))
					must(t, os.Rename(filepath.Join(moved, "f"), filepath.Join(moved, "g")))
					diff := filepath.Join(state, "move-diff")
					must(t, os.WriteFile(diff, []byte("#!/bin/sh\nset -eu\nprintf '%s\\n' \"$@\" > \"$0.args\"\nprintf 'PARITY_MOVE_DIFF\\n'\n"), 0o700))
					s := newTerminal(t)
					s.run(engine.bin, state, a, b, "-moves-experimental", "-dumbtty="+dumb, "-diff", diff+" CURRENT1 CURRENT2")
					s.wait(`\[\]|Proceed with propagating updates`)
					key := "d"
					if dumb == "true" {
						key += "\n"
					}
					s.command("write", key)
					s.wait("PARITY_MOVE_DIFF")
					args, err := os.ReadFile(diff + ".args")
					must(t, err)
					paths := strings.Split(strings.TrimSpace(string(args)), "\n")
					if len(paths) != 2 {
						t.Fatalf("diff paths=%q", paths)
					}
					contents := map[string]bool{}
					for _, path := range paths {
						data, err := os.ReadFile(path)
						must(t, err)
						contents[string(data)] = true
					}
					if !contents["original"] || !contents[otherContent] {
						t.Fatalf("diff used old move locations: %v", contents)
					}
				})
			}
		}
	}
}
