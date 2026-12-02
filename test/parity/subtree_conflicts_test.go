package parity

import "testing"

func TestSubtreeConflicts(t *testing.T) {
	for _, creation := range []bool{false, true} {
		name, path := "delete-vs-child-edit", "d/f"
		if creation {
			name, path = "delete-vs-child-create", "d/new"
		}
		t.Run(name, func(t *testing.T) {
			localLane.run(t, Scenario{
				Name:  name,
				Init:  []FileOp{{Op: "write", Path: "d/f", Data: "base"}, {Op: "write", Path: "keep", Data: "keep"}},
				Steps: []Step{{Name: "seed", Expect: Expect{Code: 0}}, {Name: "delete versus changed subtree", Ops: []FileOp{{Op: "rm", Path: "d", Side: 1}, {Op: "write", Path: path, Data: "independent", Side: 2}}, Expect: Expect{Code: 1}}},
			})
		})
	}
	t.Run("atomic", func(t *testing.T) {
		localLane.run(t, Scenario{
			Name:  "atomic-independent-children",
			Init:  []FileOp{{Op: "write", Path: "d/f", Data: "base"}, {Op: "write", Path: "d/g", Data: "base"}},
			Steps: []Step{{Name: "seed", Expect: Expect{Code: 0}}, {Name: "atomic conflict", Flags: []string{"-atomic", "Path d"}, Ops: []FileOp{{Op: "write", Path: "d/f", Data: "left", Side: 1}, {Op: "write", Path: "d/g", Data: "right", Side: 2}}, Expect: Expect{Code: 1}}},
		})
	})
}
