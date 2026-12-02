package parity

import "testing"

func TestCaseInsensitivePaths(t *testing.T) {
	for _, same := range []bool{false, true} {
		name := "conflict"
		right := "right"
		code := 1
		if same {
			name = "same-and-update"
			right = "left"
			code = 0
		}
		t.Run(name, func(t *testing.T) {
			steps := []Step{{Name: "initial", Flags: []string{"-ignorecase=true"}, Expect: Expect{Code: code}}}
			if same {
				steps = append(steps, Step{Name: "edit left", Ops: []FileOp{{Op: "write", Path: "Foo", Data: "updated", Side: 1}}, Flags: []string{"-ignorecase=true"}, Expect: Expect{Code: 0}})
			}
			localLane.run(t, Scenario{Name: name, Init: []FileOp{{Op: "write", Path: "Foo", Data: "left", Side: 1}, {Op: "write", Path: "foo", Data: right, Side: 2}}, Steps: steps})
		})
	}
}
