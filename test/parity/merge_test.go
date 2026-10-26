package parity

import "testing"

// Source-derived branches of v2.53.8 files.ml merge, through the real CLIs.
func TestMergeParity(t *testing.T) {
	for _, remote := range []bool{false, true} {
		transport := "local"
		if remote {
			transport = "ssh"
		}
		for _, tc := range []struct {
			name, command, left, right string
			code                       int
			archive                    bool
		}{
			{"new", "printf merged > NEW", "merged", "merged", 0, false},
			{"keep-temporary-files", "printf merged > NEW", "merged", "merged", 0, false},
			{"equal-outputs-nonzero", "printf merged > NEW1; printf merged > NEW2; exit 9", "merged", "merged", 0, false},
			{"unequal-outputs-zero", "printf first > NEW1; printf second > NEW2", "first", "first", 0, false},
			{"unequal-outputs-nonzero", "printf first > NEW1; printf second > NEW2; exit 9", "first", "second", 0, false},
			{"first-input-nonzero", "printf merged > CURRENT1; exit 9", "merged", "merged", 0, false},
			{"second-input", "printf merged > CURRENT2", "merged", "merged", 0, false},
			{"both-inputs-zero", "printf first > CURRENT1; printf second > CURRENT2", "second", "second", 0, false},
			{"unchanged", "true", "left changed", "right changed differently", 2, false},
			{"failed-new", "printf merged > NEW; exit 9", "left changed", "right changed differently", 2, false},
			{"missing-archive", "cat CURRENTARCH > NEW", "left changed", "right changed differently", 2, false},
			{"new2-only", "printf merged > NEW2", "left changed", "right changed differently", 3, false},
			{"newarch-only", "printf merged > NEWARCH", "left changed", "right changed differently", 3, false},
			{"archive", "cat CURRENTARCH > NEW; printf corrupt > CURRENTARCH", "base", "base", 0, true},
			{"batch-mode-and-path", "printf '%s %s' BATCHMODE PATH > NEW", "batch f", "batch f", 0, false},
		} {
			t.Run(transport+"/"+tc.name, func(t *testing.T) {
				flags := []string{"-fastcheck=false"}
				if tc.name == "keep-temporary-files" {
					flags = append(flags, "-keeptempfilesaftermerge")
				}
				if tc.archive {
					flags = append(flags, "-backupcurr", "Name f")
				}
				restartCode := 0
				if tc.left != tc.right {
					restartCode = 1
				}
				scenario := Scenario{Name: tc.name, Steps: []Step{
					{Name: "establish common version", Flags: flags, Ops: []FileOp{{Op: "write", Path: "f", Data: "base", Side: 1}}, Expect: Expect{Code: 0}},
					{Name: "merge", Flags: append(append([]string{}, flags...), "-merge", "Name f -> "+tc.command), Ops: []FileOp{
						{Op: "write", Path: "f", Data: "left changed", Side: 1},
						{Op: "write", Path: "f", Data: "right changed differently", Side: 2},
					}, Expect: Expect{Code: tc.code}, Checks: []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: tc.left}, {Side: 2, Path: "f", Kind: "file", Data: tc.right}}},
					{Name: "restart without merge", Flags: flags, Expect: Expect{Code: restartCode}},
				}}
				if remote {
					RunSSH(t, scenario)
				} else {
					Run(t, scenario)
				}
			})
		}
	}
}
