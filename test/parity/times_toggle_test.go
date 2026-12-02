package parity

import "testing"

// C-META-2: Time.Synced/NotSynced bookkeeping across times=false/true runs.
func timesToggleScenarios() []Scenario {
	times := []string{"-times=true"}
	moves := []string{"-moves-experimental", "-confirmbigdel=false", "-log", "-logfile", "@STATE/move-audit.log"}
	timedMoves := append(append([]string{}, times...), moves...)
	seed := func(path string) Step {
		return Step{Name: "copy with times", Flags: times, Ops: []FileOp{{Op: "write", Path: path, Data: "x\n", Side: 2, Mtime: 1700000052}}, Expect: Expect{Code: 0}}
	}
	retime := func(path string) Step {
		return Step{Name: "change time with times on", Flags: times, Ops: []FileOp{{Op: "touch", Path: path, Side: 2, Mtime: 1700000652}}, Expect: Expect{Code: -1}}
	}
	return []Scenario{
		{Name: "synced-entry-survives-times-off", Steps: []Step{
			seed("f"),
			{Name: "sync with times off", Expect: Expect{Code: -1}},
			retime("f"),
		}},
		{Name: "directory-properties-with-times-off-keep-synced", Steps: []Step{
			seed("d/f"),
			{Name: "directory properties with times off", Ops: []FileOp{{Op: "chmod", Path: "d", Mode: 0o700, Side: 2}}, Expect: Expect{Code: -1}},
			retime("d/f"),
		}},
		{Name: "file-properties-with-times-off-not-synced", Steps: []Step{
			seed("f"),
			{Name: "file properties with times off", Ops: []FileOp{{Op: "chmod", Path: "f", Mode: 0o600, Side: 2}}, Expect: Expect{Code: -1}},
			retime("f"),
			{Name: "settled", Flags: times, Expect: Expect{Code: -1}},
		}},
		{Name: "forced-props-from-unchanged-side-keep-synced", Steps: []Step{
			seed("f"),
			{Name: "props from unchanged side with times off", Flags: []string{"-force", "@A"}, Ops: []FileOp{{Op: "chmod", Path: "f", Mode: 0o600, Side: 2}}, Expect: Expect{Code: -1}},
			retime("f"),
			{Name: "settled", Flags: times, Expect: Expect{Code: -1}},
		}},
		{Name: "similar-time-is-not-reapplied", Steps: []Step{
			{Name: "copy with times off", Ops: []FileOp{{Op: "write", Path: "f", Data: "x\n", Side: 2, Mtime: 1700000052, Nsec: 100000000}}, Expect: Expect{Code: 0}},
			{Name: "enable times with times within a second", Flags: times, Ops: []FileOp{
				{Op: "touch", Path: "f", Side: 1, Mtime: 1700000052, Nsec: 900000000},
				{Op: "touch", Path: "f", Side: 2, Mtime: 1700000052, Nsec: 100000000},
			}, Expect: Expect{Code: -1}, SnapMtime: []string{"f"}},
			{Name: "props only", Flags: times, Ops: []FileOp{{Op: "chmod", Path: "f", Mode: 0o600, Side: 2}}, Expect: Expect{Code: -1}, SnapMtime: []string{"f"}},
		}},
		{Name: "directory-move-with-times-off-strips-synced", Steps: []Step{
			{Name: "copy with times", Flags: timedMoves, Ops: []FileOp{{Op: "write", Path: "d/f", Data: "x\n", Side: 2, Mtime: 1700000052}}, Expect: Expect{Code: 0}},
			{Name: "move with times off", Flags: moves, Ops: []FileOp{{Op: "rename", Path: "d", Data: "e", Side: 1}}, Expect: Expect{Code: 0, Moves: new(1)}},
			{Name: "change time with times on", Flags: timedMoves, Ops: []FileOp{{Op: "touch", Path: "e/f", Side: 2, Mtime: 1700000652}}, Expect: Expect{Code: -1}},
		}},
		{Name: "file-move-with-times-on", Steps: []Step{
			{Name: "copy with times off", Flags: moves, Ops: []FileOp{{Op: "write", Path: "f", Data: "x\n", Side: 2, Mtime: 1700000052}}, Expect: Expect{Code: 0}},
			{Name: "move with times on", Flags: timedMoves, Ops: []FileOp{{Op: "rename", Path: "f", Data: "g", Side: 1}}, Expect: Expect{Code: -1}},
			{Name: "settled", Flags: timedMoves, Expect: Expect{Code: -1}},
		}},
	}
}

func TestTimesToggleScenarios(t *testing.T) {
	for _, s := range timesToggleScenarios() {
		t.Run(s.Name, func(t *testing.T) { localLane.run(t, s) })
	}
}

func TestSSHTimesToggleScenarios(t *testing.T) {
	for _, s := range timesToggleScenarios() {
		t.Run(s.Name, func(t *testing.T) { sshLane.run(t, s) })
	}
}
