package parity

import "testing"

func nativeMoveMetadataScenarios() []Scenario {
	flags := []string{"-moves-experimental", "-confirmbigdel=false", "-log", "-logfile", "@STATE/move-audit.log"}
	var scenarios []Scenario
	for _, revert := range []bool{false, true} {
		name, side := "directory-child-properties", 1
		moveFlags := append([]string{}, flags...)
		ops := []FileOp{{Op: "rename", Path: "old", Data: "new", Side: side}, {Op: "chmod", Path: "new", Mode: 0o700, Side: side}, {Op: "chmod", Path: "new/f", Mode: 0o600, Side: side}}
		checks := []FileCheck{{Side: 2, Path: "old", Kind: "absent"}, {Side: 2, Path: "new/f", Kind: "file", Data: "original"}}
		to := "new"
		if revert {
			name, side, to = "reverted-directory-child-properties", 2, "old"
			moveFlags = append(moveFlags, "-force", "@A")
			ops = []FileOp{{Op: "rename", Path: "old", Data: "new", Side: side}, {Op: "chmod", Path: "new/f", Mode: 0o600, Side: side}}
			checks = []FileCheck{{Side: 2, Path: "new", Kind: "absent"}, {Side: 2, Path: "old/f", Kind: "file", Data: "original"}}
		}
		scenarios = append(scenarios, Scenario{Name: name, Init: []FileOp{{Op: "write", Path: "old/f", Data: "original"}}, Steps: []Step{
			{Name: "archive", Flags: flags, Expect: Expect{Code: 0}},
			{Name: "native rename updates root only", Flags: moveFlags, Ops: ops, Expect: Expect{Code: 0, Items: decisionCount(1), Moves: decisionCount(1)}, Moves: []MoveCheck{{Side: 2, From: "old", To: to}}, Checks: checks},
			{Name: "child property history propagates next sync", Flags: flags, Expect: Expect{Code: 0, Items: decisionCount(1), Moves: decisionCount(0)}},
			{Name: "history settled", Flags: flags, Expect: Expect{Code: 0, Items: decisionCount(0), Moves: decisionCount(0)}},
		}})
	}
	timed := append(append([]string{}, flags...), "-times")
	scenarios = append(scenarios, Scenario{Name: "file-properties-after-rename", Init: []FileOp{{Op: "write", Path: "old", Data: "original", Mtime: 1000}}, Steps: []Step{
		{Name: "archive", Flags: timed, Expect: Expect{Code: 0}},
		{Name: "rename then change properties", Flags: timed, Ops: []FileOp{{Op: "rename", Path: "old", Data: "new", Side: 1}, {Op: "chmod", Path: "new", Mode: 0o600, Side: 1}, {Op: "touch", Path: "new", Mtime: 2000, Side: 1}}, Expect: Expect{Code: 0, Items: decisionCount(1), Moves: decisionCount(1)}, Moves: []MoveCheck{{Side: 2, From: "old", To: "new"}}, SnapMtime: []string{"new"}},
		{Name: "history settled", Flags: timed, Expect: Expect{Code: 0, Items: decisionCount(0)}},
	}})
	unicode := append(append([]string{}, flags...), "-ignorecase=true")
	scoped := append(append([]string{}, flags...), "-path", "old", "-path", "parent/new", "-xattrs")
	scenarios = append(scenarios, Scenario{Name: "selected-path-creates-parent-properties", Init: []FileOp{{Op: "write", Path: "old", Data: "original"}}, Steps: []Step{
		{Name: "archive", Flags: scoped, Expect: Expect{Code: 0}},
		{Name: "move into unselected parent", Flags: scoped, Ops: []FileOp{{Op: "mkdir", Side: 1, Path: "parent"}, {Op: "chmod", Side: 1, Path: "parent", Mode: 0o700}, {Op: "xattr", Side: 1, Path: "parent", Attr: "user.move", Data: "parent attribute"}, {Op: "rename", Side: 1, Path: "old", Data: "parent/new"}}, Expect: Expect{Code: 0, Items: decisionCount(1), Moves: decisionCount(1)}, Moves: []MoveCheck{{Side: 2, From: "old", To: "parent/new"}}, SnapXattrs: []string{"parent", "parent/new"}},
		{Name: "history settled", Flags: scoped, Expect: Expect{Code: 0, Items: decisionCount(0)}, SnapXattrs: []string{"parent", "parent/new"}},
	}})
	scenarios = append(scenarios, Scenario{Name: "normalized-new-name", Init: []FileOp{{Op: "write", Path: "old", Data: "original"}}, Steps: []Step{
		{Name: "archive", Flags: unicode, Expect: Expect{Code: 0}},
		{Name: "normalize destination before raw-name property failure", Flags: unicode, Ops: []FileOp{{Op: "rename", Path: "old", Data: "cafe\u0301", Side: 1}}, Expect: Expect{Code: 2, Items: decisionCount(1), Moves: decisionCount(0)}, Moves: []MoveCheck{{Side: 2, From: "old", To: "café"}}, Checks: []FileCheck{{Side: 2, Path: "café", Kind: "file", Data: "original"}}},
		{Name: "history settled", Flags: unicode, Expect: Expect{Code: 0, Items: decisionCount(0)}},
	}})
	return scenarios
}

func TestNativeMoveMetadata(t *testing.T) {
	for _, s := range nativeMoveMetadataScenarios() {
		t.Run(s.Name, func(t *testing.T) { Run(t, s) })
	}
}

func TestSSHNativeMoveMetadata(t *testing.T) {
	for _, s := range nativeMoveMetadataScenarios() {
		t.Run(s.Name, func(t *testing.T) { RunSSH(t, s) })
	}
}
