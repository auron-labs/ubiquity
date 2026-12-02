package parity

import "testing"

func TestIntegerPreferenceLiterals(t *testing.T) {
	for _, literal := range []string{"0o644", "0x1a4", "0b110100100", "0644", "644_"} {
		t.Run(literal, func(t *testing.T) {
			localLane.run(t, Scenario{Name: literal, Init: []FileOp{{Op: "write", Path: "f", Data: "data", Side: 1}, {Op: "chmod", Path: "f", Mode: 0o777, Side: 1}}, Steps: []Step{{Name: "integer permission mask", Flags: []string{"-perms", literal}, Expect: Expect{Code: 0}}}})
		})
	}
}
