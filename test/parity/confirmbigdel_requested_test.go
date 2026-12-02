package parity

import "testing"

// C-REC-20: recon.ml:783-790 treats any requested path that is archived and
// now absent as emptied, and update.ml:2169-2173 flags a directory whose
// archived children are all ignored once its own properties change.
func confirmBigDelRequestedScenarios() []Scenario {
	return []Scenario{
		{Name: "requested-file-deleted-aborts", Steps: []Step{
			{Name: "copy d", Ops: []FileOp{
				{Op: "write", Path: "d/f", Data: "x\n", Side: 1, Mtime: 1700000002},
				{Op: "write", Path: "d/g", Data: "y\n", Side: 1, Mtime: 1700000002},
			}, Expect: Expect{Code: 0}},
			{Name: "delete requested file", Flags: []string{"-path", "d/f"}, Ops: []FileOp{{Op: "rm", Path: "d/f", Side: 1}}, Expect: Expect{Code: 3}},
		}},
		{Name: "changed-directory-with-ignored-archived-children-aborts", Steps: []Step{
			{Name: "copy d/f", Ops: []FileOp{{Op: "write", Path: "d/f", Data: "x\n", Side: 1, Mtime: 1700000002}}, Expect: Expect{Code: 0}},
			{Name: "delete d/f and change d", Flags: []string{"-path", "d", "-ignore", "Name f"}, Ops: []FileOp{
				{Op: "rm", Path: "d/f", Side: 1},
				{Op: "chmod", Path: "d", Mode: 0o700, Side: 1},
			}, Expect: Expect{Code: 3}},
		}},
	}
}

func TestConfirmBigDelRequestedPaths(t *testing.T) {
	for _, s := range confirmBigDelRequestedScenarios() {
		t.Run(s.Name, func(t *testing.T) { localLane.run(t, s) })
	}
}

func TestSSHConfirmBigDelRequestedPaths(t *testing.T) {
	for _, s := range confirmBigDelRequestedScenarios() {
		t.Run(s.Name, func(t *testing.T) { sshLane.run(t, s) })
	}
}
