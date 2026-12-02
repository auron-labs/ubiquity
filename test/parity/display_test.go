package parity

import "testing"

func TestNewFileDisplay(t *testing.T) {
	for _, l := range lanes {
		for _, side := range []int{1, 2} {
			name, pattern := "root1", `(?m)^new file ---->            example\.txt *\r?$`
			if side == 2 {
				name, pattern = "root2", `(?m)^         <---- new file   example\.txt *\r?$`
			}
			if l.remote {
				name += "-ssh"
			}
			t.Run(name, func(t *testing.T) {
				s := Scenario{Name: name, Steps: []Step{
					{Name: "initialize", Expect: Expect{Code: 0}},
					{Name: "create", Ops: []FileOp{{Op: "write", Path: "example.txt", Data: "new file", Side: side}}, Expect: Expect{Code: 0}, OutputChecks: []OutputCheck{{Pattern: pattern}}, Checks: []FileCheck{{Side: 1, Path: "example.txt", Kind: "file", Data: "new file"}, {Side: 2, Path: "example.txt", Kind: "file", Data: "new file"}}},
				}}
				l.run(t, s)
			})
		}
	}
}
