package parity

import "testing"

func TestUnsafeFastcheck(t *testing.T) {
	for _, remote := range []bool{false, true} {
		transport := "local"
		if remote {
			transport = "ssh"
		}
		run := func(t *testing.T, s Scenario) {
			if remote {
				RunSSH(t, s)
			} else {
				Run(t, s)
			}
		}
		for _, enabled := range []bool{false, true} {
			flag, name, code := "-fastercheckUNSAFE=false", "disabled", 1
			if enabled {
				flag, name, code = "-fastercheckUNSAFE=true", "enabled", 0
			}
			t.Run(transport+"/"+name, func(t *testing.T) {
				s := Scenario{Name: name, Steps: []Step{{Name: "new equal-length differing files", Flags: []string{flag}, Ops: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "one", Mtime: 1000}, {Op: "write", Side: 2, Path: "f", Data: "two", Mtime: 1000}}, Expect: Expect{Code: code}, Checks: []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "one"}, {Side: 2, Path: "f", Kind: "file", Data: "two"}}}}}
				run(t, s)
			})
		}
		t.Run(transport+"/disable-and-touch", func(t *testing.T) {
			s := Scenario{Name: "disable-and-touch", Steps: []Step{
				{Name: "establish pseudo-versions", Flags: []string{"-fastercheckUNSAFE"}, Ops: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "one", Mtime: 1000}, {Op: "write", Side: 2, Path: "f", Data: "two", Mtime: 1000}}, Expect: Expect{Code: 0, Items: decisionCount(0)}},
				{Name: "turning off does not rehash unchanged versions", Flags: []string{"-fastercheckUNSAFE=false"}, Expect: Expect{Code: 0, Items: decisionCount(0)}},
				{Name: "touch produces a conservative content update", Flags: []string{"-fastercheckUNSAFE=false"}, Ops: []FileOp{{Op: "touch", Side: 1, Path: "f", Mtime: 2000}}, Expect: Expect{Code: 0, Items: decisionCount(1)}, Checks: []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "one"}}},
				{Name: "real versions are stable after transfer", Expect: Expect{Code: 0, Items: decisionCount(0)}},
			}}
			run(t, s)
		})
		t.Run(transport+"/subtree-copy-retains-pseudo", func(t *testing.T) {
			s := Scenario{Name: "subtree-copy-pseudo", Steps: []Step{
				{Name: "copy newly discovered subtree", Flags: []string{"-fastercheckUNSAFE"}, Ops: []FileOp{{Op: "write", Side: 1, Path: "d/f", Data: "payload", Mtime: 1000}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "d/f", Kind: "file", Data: "payload"}}},
				{Name: "restart without unsafe mode", Expect: Expect{Code: 0, Items: decisionCount(0)}},
				{Name: "both copied archives still contain pseudo-versions", Ops: []FileOp{{Op: "touch", Side: 1, Path: "d/f", Mtime: 2000}}, Expect: Expect{Code: 0, Items: decisionCount(1)}},
				{Name: "restart after conversion to real versions", Expect: Expect{Code: 0, Items: decisionCount(0)}},
			}}
			run(t, s)
		})
		t.Run(transport+"/rehash-existing", func(t *testing.T) {
			s := Scenario{Name: "rehash-existing-pseudo", Steps: []Step{
				{Name: "initial pseudo-equality", Flags: []string{"-fastercheckUNSAFE"}, Ops: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "one", Mtime: 1000}, {Op: "write", Side: 2, Path: "f", Data: "two", Mtime: 1000}}, Expect: Expect{Code: 0}},
				{Name: "existing files get real hashes with fastcheck disabled", Flags: []string{"-fastercheckUNSAFE", "-fastcheck=false"}, Expect: Expect{Code: 1, Items: decisionCount(1)}},
				{Name: "resolve using verified real hashes", Flags: []string{"-fastercheckUNSAFE", "-fastcheck=false", "-prefer", "@A"}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "one"}}},
			}}
			run(t, s)
		})
		t.Run(transport+"/different-length", func(t *testing.T) {
			s := Scenario{Name: "different-length", Steps: []Step{{Name: "length remains part of the identity", Flags: []string{"-fastercheckUNSAFE"}, Ops: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "one"}, {Op: "write", Side: 2, Path: "f", Data: "longer"}}, Expect: Expect{Code: 1, Items: decisionCount(1)}}}}
			run(t, s)
		})
		t.Run(transport+"/type-change", func(t *testing.T) {
			s := Scenario{Name: "type-change-pseudo", Init: []FileOp{{Op: "mkdir", Path: "f"}}, Steps: []Step{
				{Name: "establish directories", Expect: Expect{Code: 0}},
				{Name: "newly discovered files replacing another type use pseudo-identities", Flags: []string{"-fastercheckUNSAFE"}, Ops: []FileOp{{Op: "rm", Path: "f"}, {Op: "write", Side: 1, Path: "f", Data: "one"}, {Op: "write", Side: 2, Path: "f", Data: "two"}}, Expect: Expect{Code: 0, Items: decisionCount(0)}},
			}}
			run(t, s)
		})
		t.Run(transport+"/physical-path-identity", func(t *testing.T) {
			s := Scenario{Name: "physical-path-identity", Steps: []Step{{Name: "pseudo-identities include physical path spelling", Flags: []string{"-fastercheckUNSAFE", "-ignorecase=true"}, Ops: []FileOp{{Op: "write", Side: 1, Path: "F", Data: "one"}, {Op: "write", Side: 2, Path: "f", Data: "one"}}, Expect: Expect{Code: 1, Items: decisionCount(1)}}}}
			run(t, s)
		})
		t.Run(transport+"/profile-override", func(t *testing.T) {
			s := Scenario{Name: "unsafe-profile", Profiles: &ProfileFixture{Reference: "fastercheckUNSAFE = true\n", Port: "fastercheckUNSAFE = true\n"}, Steps: []Step{
				{Name: "enable in native profile", Ops: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "one", Mtime: 1000}, {Op: "write", Side: 2, Path: "f", Data: "two", Mtime: 1000}}, Expect: Expect{Code: 0}},
				{Name: "CLI overrides profile and rehashes existing files", Flags: []string{"-fastercheckUNSAFE=false", "-fastcheck=false"}, Expect: Expect{Code: 1}},
			}}
			run(t, s)
		})
		t.Run(transport+"/metadata-still-compared", func(t *testing.T) {
			s := Scenario{Name: "unsafe-metadata", Steps: []Step{{Name: "matching pseudo-identities do not hide synchronized properties", Flags: []string{"-fastercheckUNSAFE", "-times"}, Ops: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "one", Mtime: 1000}, {Op: "write", Side: 2, Path: "f", Data: "two", Mtime: 2000}}, Expect: Expect{Code: 1, Items: decisionCount(1)}}}}
			run(t, s)
		})
	}
}
