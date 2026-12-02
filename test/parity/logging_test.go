package parity

import "testing"

func loggingScenarios() []Scenario {
	var scenarios []Scenario
	for _, mode := range []string{"normal", "silent", "terse", "disabled"} {
		flags := []string{"-logfile", "actions.log"}
		if mode == "silent" {
			flags = append(flags, "-silent")
		}
		if mode == "terse" {
			flags = append(flags, "-terse")
		}
		if mode == "disabled" {
			flags = append(flags, "-log=false")
		}
		check := func(pattern string) []FileCheck {
			if mode == "disabled" {
				return []FileCheck{{Side: 4, Path: "actions.log", Kind: "absent"}}
			}
			return []FileCheck{{Side: 4, Path: "actions.log", Kind: "match", Data: pattern}}
		}
		scenarios = append(scenarios, Scenario{Name: mode, Steps: []Step{
			{Name: "empty run logs only startup", Flags: flags, Expect: Expect{Code: 0}, Checks: check(`(?s)\A\nUnison .* log started at [^\n]+\n\nRoots:\n  [^\n]+\n  [^\n]+\n\n\z`)},
			{Name: "copy", Flags: flags, Ops: []FileOp{{Op: "write", Path: "f", Data: "original", Side: 1}, {Op: "write", Path: "keep", Data: "survivor", Side: 1}}, Expect: Expect{Code: 0}, Checks: check(`(?s)started propagating changes.*\[BGN\] Copying f from [^\n]+ to [^\n]+\n.*\[END\] Copying f\n.*finished propagating changes.*Synchronization complete`)},
			{Name: "update", Flags: flags, Ops: []FileOp{{Op: "write", Path: "f", Data: "updated content", Side: 1}}, Expect: Expect{Code: 0}, Checks: check(`(?s)\[BGN\] Updating file f from [^\n]+ to [^\n]+\n\[END\] Updating file f\n.*Synchronization complete[^\n]+\(1 item transferred, 0 skipped, 0 failed\)`)},
			{Name: "properties", Flags: flags, Ops: []FileOp{{Op: "chmod", Path: "f", Mode: 0o600, Side: 1}}, Expect: Expect{Code: 0}, Checks: check(`(?s)\[BGN\] Copying properties for f from [^\n]+ to [^\n]+\n\[END\] Copying properties for f\n`)},
			{Name: "delete", Flags: flags, Ops: []FileOp{{Op: "rm", Path: "f", Side: 1}}, Expect: Expect{Code: 0}, Checks: check(`(?s)\[BGN\] Deleting f from [^\n]+\n\[END\] Deleting f\n`)},
			{Name: "conflict", Flags: flags, Ops: []FileOp{{Op: "write", Path: "keep", Data: "left conflict", Side: 1}, {Op: "write", Path: "keep", Data: "right conflict", Side: 2}}, Expect: Expect{Code: 1}, Checks: check(`(?s)Synchronization complete[^\n]+\(0 items transferred, 1 skipped, 0 failed\)\n  skipped: keep \([^\n]+\)\n`)},
		}})
	}
	scenarios = append(scenarios, Scenario{Name: "missing-log-parent", Steps: []Step{{
		Name: "open error is fatal before copy", Flags: []string{"-logfile", "missing/actions.log"},
		Ops: []FileOp{{Op: "write", Path: "f", Data: "original", Side: 1}}, Expect: Expect{Code: 3},
		Checks: []FileCheck{{Side: 2, Path: "f", Kind: "absent"}},
	}}})
	return scenarios
}

func TestLogging(t *testing.T) {
	for _, s := range loggingScenarios() {
		t.Run(s.Name, func(t *testing.T) { localLane.run(t, s) })
	}
}

func TestSSHLogging(t *testing.T) {
	for _, s := range loggingScenarios() {
		t.Run(s.Name, func(t *testing.T) { sshLane.run(t, s) })
	}
}
