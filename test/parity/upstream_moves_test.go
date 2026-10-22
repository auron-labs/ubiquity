// SPDX-License-Identifier: GPL-3.0-or-later
// Adapted from Unison src/test.ml, Copyright 1999-2020 Benjamin C. Pierce.
// See LICENSE.upstream.
package parity

import "testing"

func upstreamMoveScenarios() []Scenario {
	flags := []string{"-moves-experimental", "-confirmbigdel=false"}
	seed := []FileOp{{Op: "write", Path: "x", Data: "foo", Side: 1}, {Op: "write", Path: "y", Data: "bar", Side: 1}, {Op: "write", Path: "c/b", Data: "quu", Side: 1}, {Op: "write", Path: "d/a", Data: "barr", Side: 1}}
	var scenarios []Scenario
	for _, tc := range []struct{ name, from, to string }{
		{"file-rename", "x", "z"}, {"directory-rename", "d", "e"},
		{"file-move", "x", "d/x"}, {"directory-move", "d", "c/d"},
	} {
		scenarios = append(scenarios, Scenario{Name: "moves-1-" + tc.name, Steps: []Step{
			{Name: "seed", Flags: flags, Ops: seed, Expect: Expect{Code: 0}},
			{Name: "propagate move", Flags: flags, Ops: []FileOp{{Op: "rename", Path: tc.from, Data: tc.to, Side: 1}}, Expect: Expect{Code: 0}, Moves: []MoveCheck{{Side: 2, From: tc.from, To: tc.to}}, Checks: []FileCheck{{Side: 2, Path: tc.from, Kind: "absent"}}},
		}})
		scenarios = append(scenarios, Scenario{Name: "moves-2-revert-" + tc.name, Steps: []Step{
			{Name: "seed", Flags: flags, Ops: seed, Expect: Expect{Code: 0}},
			{Name: "revert remote move", Flags: append(append([]string{}, flags...), "-force", "@A"), Ops: []FileOp{{Op: "rename", Path: tc.from, Data: tc.to, Side: 2}}, Expect: Expect{Code: 0}, Moves: []MoveCheck{{Side: 2, From: tc.from, To: tc.from}}, Checks: []FileCheck{{Side: 2, Path: tc.to, Kind: "absent"}}},
		}})
	}
	for _, tc := range []struct{ name, from, to string }{
		{"file-over-directory", "x", "c"}, {"directory-over-file", "d", "y"},
	} {
		scenarios = append(scenarios, Scenario{Name: "moves-3-" + tc.name, Steps: []Step{
			{Name: "seed", Flags: flags, Ops: seed, Expect: Expect{Code: 0}},
			{Name: "overwrite target with move", Flags: flags, Ops: []FileOp{{Op: "rm", Path: tc.to, Side: 1}, {Op: "rename", Path: tc.from, Data: tc.to, Side: 1}}, Expect: Expect{Code: 0}, Moves: []MoveCheck{{Side: 2, From: tc.from, To: tc.to}}},
		}})
		scenarios = append(scenarios, Scenario{Name: "moves-4-revert-" + tc.name, Steps: []Step{
			{Name: "seed", Flags: flags, Ops: seed, Expect: Expect{Code: 0}},
			{Name: "revert overwriting move", Flags: append(append([]string{}, flags...), "-force", "@A"), Ops: []FileOp{{Op: "rm", Path: tc.to, Side: 2}, {Op: "rename", Path: tc.from, Data: tc.to, Side: 2}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "x", Kind: "file", Data: "foo"}, {Side: 2, Path: "d/a", Kind: "file", Data: "barr"}, {Side: 2, Path: "y", Kind: "file", Data: "bar"}, {Side: 2, Path: "c/b", Kind: "file", Data: "quu"}}},
		}})
	}
	for _, conflict := range []string{"delete", "update", "create-file", "create-directory"} {
		ops := []FileOp{{Op: "rename", Path: "x", Data: "z", Side: 1}}
		destination := "z"
		switch conflict {
		case "delete":
			destination = "c"
			ops = []FileOp{{Op: "rm", Path: "c", Side: 1}, {Op: "rename", Path: "x", Data: "c", Side: 1}, {Op: "rm", Path: "c", Side: 2}}
		case "update":
			ops = append(ops, FileOp{Op: "write", Path: "x", Data: "fooz", Side: 2})
		case "create-file":
			ops = append(ops, FileOp{Op: "write", Path: "z", Data: "fooz", Side: 2})
		case "create-directory":
			ops = append(ops, FileOp{Op: "mkdir", Path: "z", Side: 2})
		}
		resolve := Step{Name: "resolve rename conflict", Flags: append(append([]string{}, flags...), "-force", "@A"), Ops: ops, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: destination, Kind: "file", Data: "foo"}, {Side: 2, Path: "x", Kind: "absent"}}}
		if conflict != "update" {
			resolve.Moves = []MoveCheck{{Side: 2, From: "x", To: destination}}
		}
		scenarios = append(scenarios, Scenario{Name: "moves-5-conflict-" + conflict, Steps: []Step{
			{Name: "seed", Flags: flags, Ops: seed, Expect: Expect{Code: 0}},
			resolve,
		}})
	}
	for _, conflict := range []string{"delete", "update", "create-file"} {
		ops := []FileOp{{Op: "rm", Path: "y", Side: 1}, {Op: "rename", Path: "c", Data: "y", Side: 1}, {Op: "rm", Path: "y", Side: 2}}
		from, to, data := "c", "y", "quu"
		if conflict == "create-file" {
			to = "z"
			ops = []FileOp{{Op: "rename", Path: "c", Data: "z", Side: 1}, {Op: "write", Path: "z", Data: "fooz", Side: 2}}
		}
		if conflict == "update" {
			from, to, data = "d", "e", "barr"
			ops = []FileOp{{Op: "rm", Path: "y"}, {Op: "rm", Path: "c"}, {Op: "rename", Path: "d", Data: "e", Side: 1}, {Op: "rename", Path: "d/a", Data: "d/b", Side: 2}}
		}
		child := "b"
		if conflict == "update" {
			child = "a"
		}
		resolve := Step{Name: "resolve directory rename conflict", Flags: append(append([]string{}, flags...), "-force", "@A"), Ops: ops, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: to + "/" + child, Kind: "file", Data: data}, {Side: 2, Path: from, Kind: "absent"}}}
		if conflict != "update" {
			resolve.Moves = []MoveCheck{{Side: 2, From: from, To: to}}
		}
		scenarios = append(scenarios, Scenario{Name: "moves-5-directory-conflict-" + conflict, Steps: []Step{
			{Name: "seed", Flags: flags, Ops: seed, Expect: Expect{Code: 0}}, resolve,
		}})
	}
	for _, revert := range []bool{false, true} {
		name, side := "moves-1-multi-rename", 1
		multiFlags := append([]string{}, flags...)
		checks := []FileCheck{{Side: 2, Path: "c/z", Kind: "file", Data: "bar"}, {Side: 2, Path: "e/a", Kind: "file", Data: "barr"}, {Side: 2, Path: "o", Kind: "file", Data: "bah"}}
		moves := []MoveCheck{{Side: 2, From: "x", To: "c/x"}, {Side: 2, From: "z", To: "o"}, {Side: 2, From: "d", To: "e"}}
		if revert {
			name, side = "moves-2-revert-multi-rename", 2
			multiFlags = append(multiFlags, "-force", "@A")
			checks = []FileCheck{{Side: 2, Path: "c/z", Kind: "absent"}, {Side: 2, Path: "x", Kind: "file", Data: "foo"}, {Side: 2, Path: "z", Kind: "file", Data: "bah"}, {Side: 2, Path: "d/a", Kind: "file", Data: "barr"}}
			moves = []MoveCheck{{Side: 2, From: "x", To: "x"}, {Side: 2, From: "z", To: "z"}, {Side: 2, From: "d", To: "d"}}
		}
		scenarios = append(scenarios, Scenario{Name: name, Steps: []Step{
			{Name: "seed", Flags: flags, Ops: append(append([]FileOp{}, seed...), FileOp{Op: "write", Path: "z", Data: "bah", Side: 1}), Expect: Expect{Code: 0, Items: decisionCount(5)}},
			{Name: "three renames and one new file", Flags: multiFlags, Ops: []FileOp{{Op: "rename", Path: "z", Data: "o", Side: side}, {Op: "rename", Path: "x", Data: "c/x", Side: side}, {Op: "write", Path: "c/z", Data: "bar", Side: side}, {Op: "rename", Path: "d", Data: "e", Side: side}}, Expect: Expect{Code: 0, Items: decisionCount(4)}, Moves: moves, Checks: checks},
		}})
	}
	scenarios = append(scenarios, Scenario{Name: "moves-1-non-rename", Steps: []Step{
		{Name: "seed", Flags: flags, Ops: []FileOp{{Op: "write", Path: "y", Data: "bar", Side: 1}}, Expect: Expect{Code: 0, Items: decisionCount(1)}},
		{Name: "different content is not a rename", Flags: flags, Ops: []FileOp{{Op: "rm", Path: "y", Side: 1}, {Op: "write", Path: "x", Data: "bah", Side: 1}}, Expect: Expect{Code: 0, Items: decisionCount(2)}, Checks: []FileCheck{{Side: 2, Path: "x", Kind: "file", Data: "bah"}, {Side: 2, Path: "y", Kind: "absent"}}},
	}})
	for i := range scenarios {
		for j := range scenarios[i].Steps {
			step := &scenarios[i].Steps[j]
			step.Expect.Moves = decisionCount(len(step.Moves))
			step.Flags = append(append([]string{}, step.Flags...), "-log", "-logfile", "@STATE/move-audit.log")
			if scenarios[i].Steps[j].Expect.Items == nil {
				n := 1
				if j == 0 {
					n = 4
				}
				scenarios[i].Steps[j].Expect.Items = decisionCount(n)
			}
		}
	}
	return scenarios
}

func TestUpstreamMoves(t *testing.T) {
	for _, s := range upstreamMoveScenarios() {
		t.Run(s.Name, func(t *testing.T) { Run(t, s) })
	}
}

func TestUpstreamSSHMoves(t *testing.T) {
	for _, s := range upstreamMoveScenarios() {
		t.Run(s.Name, func(t *testing.T) { RunSSH(t, s) })
	}
}
