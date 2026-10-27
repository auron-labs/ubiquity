package parity

import "testing"

func fractionalTimeScenarios() []Scenario {
	flags := []string{"-times"}
	scenarios := []Scenario{
		{Name: "fractional-second-tolerance", Init: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "payload", Mtime: 1000, Nsec: 100000000}}, Steps: []Step{
			{Name: "archive", Flags: flags, Expect: Expect{Code: 0}, SnapMtime: []string{"f"}},
			{Name: "one truncated second apart", Flags: flags, Ops: []FileOp{{Op: "touch", Side: 1, Path: "f", Mtime: 1001, Nsec: 900000000}}, Expect: Expect{Code: 0, Items: decisionCount(0)}, SnapMtime: []string{"f"}},
			{Name: "restart without changes", Flags: flags, Expect: Expect{Code: 0, Items: decisionCount(0)}, SnapMtime: []string{"f"}},
			{Name: "cross original archive boundary", Flags: flags, Ops: []FileOp{{Op: "touch", Side: 1, Path: "f", Mtime: 1002, Nsec: 100000000}}, Expect: Expect{Code: 0}, SnapMtime: []string{"f"}},
			{Name: "settled", Flags: flags, Expect: Expect{Code: 0, Items: decisionCount(0)}, SnapMtime: []string{"f"}},
		}},
		{Name: "negative-time-tolerance", Init: []FileOp{{Op: "write", Path: "f", Data: "payload", Mtime: -2, Nsec: 100000000}}, Steps: []Step{
			{Name: "archive", Flags: flags, Expect: Expect{Code: 0}, SnapMtime: []string{"f"}},
			{Name: "truncate negative seconds toward zero", Flags: flags, Ops: []FileOp{{Op: "touch", Side: 1, Path: "f", Mtime: 0, Nsec: 100000000}}, Expect: Expect{Code: 0, Items: decisionCount(0)}, SnapMtime: []string{"f"}},
		}},
		{Name: "negative-time-write-failure", Init: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "payload", Mtime: -2, Nsec: 100000000}}, Steps: []Step{
			{Name: "fractional negative utimes fails", Flags: flags, Expect: Expect{Code: 2}, ReferenceTransferTemp: &FileCheck{Path: "f", Data: "payload"}, Checks: []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "payload"}, {Side: 2, Path: "f", Kind: "absent"}}},
			{Name: "retry retains original and absent destination", Flags: flags, Expect: Expect{Code: 2}, ReferenceTransferTemp: &FileCheck{Path: "f", Data: "payload"}, Checks: []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "payload"}, {Side: 2, Path: "f", Kind: "absent"}}},
			{Name: "recover with representable time", Flags: flags, Ops: []FileOp{{Op: "touch", Side: 1, Path: "f", Nsec: 100000000}}, Expect: Expect{Code: 0}, SnapMtime: []string{"f"}},
			{Name: "settled", Flags: flags, Expect: Expect{Code: 0, Items: decisionCount(0)}, SnapMtime: []string{"f"}},
		}},
		{Name: "modern-epoch-time-write", Init: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "payload", Mtime: 2000000000, Nsec: 300}}, Steps: []Step{
			{Name: "copy through source timestamp precision", Flags: flags, Expect: Expect{Code: 0}, SnapMtime: []string{"f"}},
			{Name: "settled", Flags: flags, Expect: Expect{Code: 0, Items: decisionCount(0)}, SnapMtime: []string{"f"}},
		}},
	}
	for _, clock := range []struct {
		name      string
		sec, nsec int64
	}{
		{"epoch-zero", 0, 0},
		{"positive-microseconds", 1000, 123456789},
		{"negative-whole-second", -2, 0},
		{"negative-submicrosecond", -1, 999999999},
	} {
		scenarios = append(scenarios, Scenario{Name: clock.name, Init: []FileOp{
			{Op: "write", Side: 1, Path: "f", Data: "payload"},
			{Op: "touch", Side: 1, Path: "f", Mtime: clock.sec, Nsec: clock.nsec},
		}, Steps: []Step{
			{Name: "copy timestamp", Flags: flags, Expect: Expect{Code: 0}, SnapMtime: []string{"f"}},
			{Name: "settled", Flags: flags, Expect: Expect{Code: 0, Items: decisionCount(0)}, SnapMtime: []string{"f"}},
		}})
	}
	for _, direction := range []string{"older", "newer"} {
		scenarios = append(scenarios, Scenario{Name: direction + "-rounded-equal", Steps: []Step{{
			Name: "equal floating-point mtimes retain conflict", Flags: []string{"-times", "-prefer", direction},
			Ops:    []FileOp{{Op: "write", Side: 1, Path: "f", Data: "first", Mtime: 2000000000, Nsec: 1}, {Op: "write", Side: 2, Path: "f", Data: "second", Mtime: 2000000000, Nsec: 2}},
			Expect: Expect{Code: 1}, Checks: []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "first"}, {Side: 2, Path: "f", Kind: "file", Data: "second"}}, SnapMtime: []string{"f"},
		}}})
	}
	return scenarios
}

func TestFractionalTimes(t *testing.T) {
	for _, s := range fractionalTimeScenarios() {
		t.Run(s.Name, func(t *testing.T) { Run(t, s) })
	}
}

func TestSSHFractionalTimes(t *testing.T) {
	for _, s := range fractionalTimeScenarios() {
		t.Run(s.Name, func(t *testing.T) { RunSSH(t, s) })
	}
}
