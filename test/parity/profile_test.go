package parity

import "testing"

func profileScenarios() []Scenario {
	return []Scenario{
		{Name: "profile-list-flags-append", Profiles: &ProfileFixture{
			Reference: "ignore = Name *.tmp\n", Port: "ignore = new Listing { \"Name *.tmp\" }\n",
		}, Steps: []Step{{Name: "both sources contribute ignore patterns", Flags: []string{"-ignore", "Name *.log"}, Ops: []FileOp{
			{Op: "write", Path: "from-profile.tmp", Data: "profile", Side: 1},
			{Op: "write", Path: "from-cli.log", Data: "cli", Side: 1},
			{Op: "write", Path: "keep.txt", Data: "kept", Side: 1},
		}, Expect: Expect{Code: 0, Items: new(1)}, Checks: []FileCheck{{Side: 2, Path: "from-profile.tmp", Kind: "absent"}, {Side: 2, Path: "from-cli.log", Kind: "absent"}, {Side: 2, Path: "keep.txt", Kind: "file", Data: "kept"}}}}},
		{Name: "profile-direction-override", Profiles: &ProfileFixture{
			Reference: "prefer = @A\n", Port: "prefer = \"@A\"\n",
		}, Steps: []Step{
			{Name: "profile chooses first replica", Ops: []FileOp{{Op: "write", Path: "f", Data: "first", Side: 1, Mtime: 1000}, {Op: "write", Path: "f", Data: "second", Side: 2, Mtime: 1000}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "first"}}},
			{Name: "CLI scalar overrides profile", Flags: []string{"-prefer", "@B"}, Ops: []FileOp{{Op: "write", Path: "f", Data: "new first", Side: 1, Mtime: 3000}, {Op: "write", Path: "f", Data: "new second version", Side: 2, Mtime: 3000}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "new second version"}, {Side: 2, Path: "f", Kind: "file", Data: "new second version"}}},
		}},
		{Name: "profile-boolean-override", Profiles: &ProfileFixture{
			Reference: "confirmbigdel = false\n", Port: "confirmbigdel = false\n",
		}, Init: []FileOp{{Op: "write", Path: "only", Data: "original"}}, Steps: []Step{
			{Name: "archive", Expect: Expect{Code: 0}},
			{Name: "profile allows whole-root deletion", Ops: []FileOp{{Op: "rm", Path: "only", Side: 1}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "only", Kind: "absent"}}},
			{Name: "recreate", Ops: []FileOp{{Op: "write", Path: "only", Data: "restored", Side: 1}}, Expect: Expect{Code: 0}},
			{Name: "CLI restores deletion guard", Flags: []string{"-confirmbigdel=true"}, Ops: []FileOp{{Op: "rm", Path: "only", Side: 1}}, Expect: Expect{Code: 3}, Checks: []FileCheck{{Side: 2, Path: "only", Kind: "file", Data: "restored"}}},
		}},
	}
}

func TestProfileParity(t *testing.T) {
	for _, s := range profileScenarios() {
		t.Run(s.Name, func(t *testing.T) { localLane.run(t, s) })
	}
}

func TestProfileSSHParity(t *testing.T) {
	for _, s := range profileScenarios() {
		t.Run(s.Name, func(t *testing.T) { sshLane.run(t, s) })
	}
}
