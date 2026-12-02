package parity

import "testing"

// C-META-2: seed 2 shrank to copying a file with times disabled, then
// enabling times on the existing archives. Keep the differential failure red.
func TestRandomRegressionTimesAfterCopy(t *testing.T) {
	localLane.run(t, Scenario{Name: "times-enabled-after-copy", Steps: []Step{
		{Name: "copy with default times", Ops: []FileOp{
			{Op: "write", Path: "dir/child", Data: "old bytes\n", Side: 2, Mtime: 1700000052},
			{Op: "chmod", Path: "dir/child", Mode: 0o600, Side: 2},
		}, Expect: Expect{Code: 0}},
		{Name: "enable times on existing archives", Flags: []string{"-times=true"}, Expect: Expect{Code: -1}},
	}})
}
