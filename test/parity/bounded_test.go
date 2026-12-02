package parity

import "testing"

// Exhaust all pairs of post-sync states for one path, then restart each
// engine again to expose archive/history differences. This is a bounded
// model, not an enumeration of arbitrary trees or operation sequences.
func TestBoundedStates(t *testing.T) {
	states := []string{"unchanged", "absent", "file-alpha", "file-beta", "directory", "symlink"}
	for _, left := range states {
		for _, right := range states {
			t.Run(left+"_"+right, func(t *testing.T) {
				var ops []FileOp
				for i, state := range []string{left, right} {
					if state == "unchanged" {
						continue
					}
					ops = append(ops, FileOp{Op: "rm", Path: "name with spaces", Side: i + 1})
					op := FileOp{Path: "name with spaces", Side: i + 1}
					switch state {
					case "absent":
						continue
					case "file-alpha", "file-beta":
						op.Op, op.Data, op.Mtime = "write", state, 1700000010
					case "directory":
						op.Op = "mkdir"
					case "symlink":
						op.Op, op.Data = "symlink", "keep"
					}
					ops = append(ops, op)
				}
				localLane.run(t, Scenario{
					Name: left + "_" + right,
					Init: []FileOp{{Op: "write", Path: "name with spaces", Data: "base", Mtime: 1700000000}, {Op: "write", Path: "keep", Data: "keep"}},
					Steps: []Step{
						{Name: "seed", Expect: Expect{Code: 0}},
						{Name: "independent edits", Ops: ops, Expect: Expect{Code: -1}},
						{Name: "restart without edits", Expect: Expect{Code: -1}},
					},
				})
			})
		}
	}
}
