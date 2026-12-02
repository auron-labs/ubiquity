package parity

import (
	"regexp"
	"slices"
	"testing"
)

func diagnosticScenarios() []Scenario {
	var scenarios []Scenario
	for _, tc := range []struct {
		name                 string
		flags, modules       []string
		clock, timed, silent bool
	}{
		{"none", nil, nil, false, false, false},
		{"recon", []string{"-debug", "recon"}, []string{"recon"}, false, false, false},
		{"update", []string{"-debug", "update"}, []string{"update"}, false, false, false},
		{"update-plus", []string{"-debug", "update+"}, []string{"update", "update+"}, false, false, false},
		{"update-double-plus", []string{"-debug", "update++"}, []string{"update+"}, false, false, false},
		{"copy", []string{"-debug", "copy"}, []string{"copy"}, false, false, false},
		{"all", []string{"-debug", "all"}, []string{"update", "recon", "copy"}, false, false, false},
		{"all-plus", []string{"-debug", "all+"}, []string{"update", "update+", "recon", "copy"}, false, false, false},
		{"verbose", []string{"-debug", "verbose"}, []string{"update", "update+", "recon", "copy"}, false, false, false},
		{"unknown", []string{"-debug", "unknown-module"}, nil, false, false, false},
		{"case-sensitive", []string{"-debug", "UPDATE"}, nil, false, false, false},
		{"clock-on", []string{"-debug", "update", "-debugtimes"}, []string{"update"}, true, false, false},
		{"clock-off", []string{"-debug", "update", "-debugtimes=false"}, []string{"update"}, false, false, false},
		{"terse-debug", []string{"-debug", "recon", "-terse"}, []string{"recon"}, false, false, false},
		{"silent-debug", []string{"-debug", "recon", "-silent"}, []string{"recon"}, false, false, true},
		{"timers-on", []string{"-timers"}, nil, false, true, false},
		{"timers-off", []string{"-timers=false"}, nil, false, false, false},
		{"timers-terse", []string{"-timers", "-terse"}, nil, false, false, false},
		{"timers-silent", []string{"-timers", "-silent"}, nil, false, false, true},
		{"timers-clock", []string{"-timers", "-debug", "update", "-debugtimes"}, []string{"update"}, true, true, false},
		{"timers-terse-debug", []string{"-timers", "-terse", "-debug", "unknown-module"}, nil, false, false, false},
	} {
		flags := append([]string{"-log=false", "-color=false"}, tc.flags...)
		s := Scenario{Name: tc.name, Steps: []Step{
			{Name: "create", Flags: flags, Ops: []FileOp{{Op: "write", Path: "f", Data: "original", Side: 1}}, Expect: Expect{Code: 0}},
			{Name: "unchanged", Flags: flags, Expect: Expect{Code: 0}},
			{Name: "update", Flags: flags, Ops: []FileOp{{Op: "write", Path: "f", Data: "updated payload", Side: 1}}, Expect: Expect{Code: 0}},
		}}
		for i := range s.Steps {
			step := &s.Steps[i]
			data, items := "original", 1
			if i == 1 {
				items = 0
			}
			if i == 2 {
				data = "updated payload"
			}
			if !tc.silent {
				step.Expect.Items = new(items)
			}
			step.Checks = []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: data}, {Side: 4, Path: "unison.log", Kind: "absent"}}
			for _, module := range []string{"update", "update+", "recon", "copy"} {
				present := slices.Contains(tc.modules, module) && (module != "copy" || i != 1)
				step.OutputChecks = append(step.OutputChecks, OutputCheck{Pattern: `\[(?:[0-9]{2}:[0-9]{2}:[0-9]{2}: )?` + regexp.QuoteMeta(module) + `\]`, Absent: !present})
			}
			step.OutputChecks = append(step.OutputChecks,
				OutputCheck{Pattern: `\[[0-9]{2}:[0-9]{2}:[0-9]{2}: update\]`, Absent: !tc.clock},
				OutputCheck{Pattern: `Collecting changes \([0-9]+\.[0-9]{2} seconds\)`, Absent: !tc.timed},
				OutputCheck{Pattern: `Transmitting all files \([0-9]+\.[0-9]{2} seconds\)`, Absent: !tc.timed || i == 1})
			if slices.Contains(tc.modules, "update") {
				step.OutputChecks = append(step.OutputChecks, OutputCheck{Pattern: `findOnRoot `})
			}
			if slices.Contains(tc.modules, "recon") {
				step.OutputChecks = append(step.OutputChecks, OutputCheck{Pattern: `reconcileAll`})
			}
			if slices.Contains(tc.flags, "-debug") {
				step.OutputChecks = append(step.OutputChecks, OutputCheck{Pattern: `Roots:\r?\n`})
			}
			if tc.timed && tc.clock {
				step.OutputChecks = append(step.OutputChecks, OutputCheck{Pattern: `\[[0-9]{2}:[0-9]{2}:[0-9]{2}\] Collecting changes`})
			}
		}
		scenarios = append(scenarios, s)
	}
	return scenarios
}

func TestDiagnostics(t *testing.T) {
	for _, s := range diagnosticScenarios() {
		t.Run(s.Name, func(t *testing.T) { localLane.run(t, s) })
	}
}

func TestSSHDiagnostics(t *testing.T) {
	for _, s := range diagnosticScenarios() {
		t.Run(s.Name, func(t *testing.T) { sshLane.run(t, s) })
	}
}
