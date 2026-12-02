package parity

import "testing"

func configBehaviorScenarios() []Scenario {
	var scenarios []Scenario
	for _, value := range []string{"true", "false"} {
		kind := "file"
		if value == "true" {
			kind = "absent"
		}
		scenarios = append(scenarios, Scenario{Name: "ignorecase-pattern-" + value, Steps: []Step{{
			Name: "pattern comparison obeys case setting", Flags: []string{"-ignorecase=" + value, "-ignore", "Name case.txt"},
			Ops:    []FileOp{{Op: "write", Path: "Case.txt", Data: "case-sensitive payload", Side: 1}, {Op: "write", Path: "keep", Data: "kept", Side: 1}},
			Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "Case.txt", Kind: kind}, {Side: 2, Path: "keep", Kind: "file", Data: "kept"}},
		}}})
		code := 0
		if value == "true" {
			code = 1
		}
		scenarios = append(scenarios, Scenario{Name: "unicode-casefold-" + value, Steps: []Step{{
			Name: "Unicode versus Latin-1 comparison", Flags: []string{"-ignorecase=true", "-unicode=" + value},
			Ops:    []FileOp{{Op: "write", Path: "Ä.txt", Data: "uppercase version", Side: 1}, {Op: "write", Path: "ä.txt", Data: "lowercase version", Side: 2}},
			Expect: Expect{Code: code},
		}}})
		last := &scenarios[len(scenarios)-1].Steps[0]
		if value == "false" {
			last.Checks = []FileCheck{{Side: 1, Path: "ä.txt", Kind: "file", Data: "lowercase version"}, {Side: 2, Path: "Ä.txt", Kind: "file", Data: "uppercase version"}}
		}
		kind = "absent"
		if value == "true" {
			kind = "file"
		}
		scenarios = append(scenarios, Scenario{Name: "ignorearchives-deletion-" + value, Init: []FileOp{{Op: "write", Path: "f", Data: "original"}, {Op: "write", Path: "keep", Data: "survivor"}}, Steps: []Step{
			{Name: "archive", Expect: Expect{Code: 0}},
			{Name: "deletion versus first-sync semantics", Flags: []string{"-ignorearchives=" + value}, Ops: []FileOp{{Op: "rm", Path: "f", Side: 1}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 1, Path: "f", Kind: kind}, {Side: 2, Path: "f", Kind: kind}}},
		}})
	}
	ops := []FileOp{{Op: "write", Path: "f", Data: "payload", Side: 1}, {Op: "chmod", Path: "f", Mode: 0o600, Side: 1}, {Op: "symlink", Path: "l", Data: "f", Side: 1}}
	scenarios = append(scenarios, Scenario{Name: "fat-disables-links-and-permissions", Steps: []Step{{Name: "FAT defaults", Flags: []string{"-fat"}, Ops: ops, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "l", Kind: "absent"}, {Side: 2, Path: "f", Kind: "file", Data: "payload"}}}}},
		Scenario{Name: "fat-explicit-overrides", Steps: []Step{{Name: "explicit preferences beat FAT defaults", Flags: []string{"-fat", "-links=true", "-perms", "511", "-dontchmod=false", "-ignorecase=false"}, Ops: ops, Expect: Expect{Code: 0}}}})
	return scenarios
}

func TestConfigBehavior(t *testing.T) {
	for _, s := range configBehaviorScenarios() {
		t.Run(s.Name, func(t *testing.T) { localLane.run(t, s) })
	}
}

func TestConfigSSHBehavior(t *testing.T) {
	for _, s := range configBehaviorScenarios() {
		t.Run(s.Name, func(t *testing.T) { sshLane.run(t, s) })
	}
}
