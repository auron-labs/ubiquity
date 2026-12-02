package parity

import "testing"

func TestFollowedDestination(t *testing.T) {
	localLane.run(t, Scenario{Name: "followed-destination", Init: []FileOp{{Op: "write", Path: "target", Data: "base", Side: 1}, {Op: "symlink", Path: "link", Data: "target", Side: 1}}, Steps: []Step{
		{Name: "seed", Flags: []string{"-follow", "Name link"}, Expect: Expect{Code: 0}},
		{Name: "reverse update", Ops: []FileOp{{Op: "write", Path: "link", Data: "updated", Side: 2}}, Flags: []string{"-follow", "Name link"}, Expect: Expect{Code: 0}},
	}})
}
