package parity

import "testing"

// C-REC-20: update.ml:1964-1966 flags a directory as emptied only when it has
// no entries at all, so entries matching `ignore` still count as present.
func confirmBigDelIgnoredScenarios() []Scenario {
	ignore := func(spec string, extra ...string) []string {
		return append([]string{"-ignore", spec}, extra...)
	}
	return []Scenario{
		{Name: "root-holding-only-ignored-entry-is-not-emptied", Steps: []Step{
			{Name: "copy case from B", Flags: []string{"-prefer", "@B"}, Ops: []FileOp{{Op: "write", Path: "case", Data: "x\n", Side: 2, Mtime: 1700000002}}, Expect: Expect{Code: 0}},
			{Name: "create dir with case ignored", Flags: ignore("Name case"), Ops: []FileOp{{Op: "write", Path: "dir/child", Data: "y\n", Side: 1, Mtime: 1700000131}}, Expect: Expect{Code: 0}},
		}},
		{Name: "requested-path-holding-only-ignored-entry-is-not-emptied", Steps: []Step{
			{Name: "copy d/f", Ops: []FileOp{{Op: "write", Path: "d/f", Data: "x\n", Side: 1, Mtime: 1700000002}}, Expect: Expect{Code: 0}},
			{Name: "delete d/f leaving an ignored entry", Flags: ignore("Name ig", "-path", "d"), Ops: []FileOp{
				{Op: "rm", Path: "d/f", Side: 1},
				{Op: "write", Path: "d/ig", Data: "z\n", Side: 1, Mtime: 1700000131},
			}, Expect: Expect{Code: 0}},
		}},
		{Name: "archived-children-all-ignored-leave-nothing-to-flag", Steps: []Step{
			{Name: "copy f", Ops: []FileOp{{Op: "write", Path: "f", Data: "x\n", Side: 1, Mtime: 1700000002}}, Expect: Expect{Code: 0}},
			{Name: "delete f with f ignored", Flags: ignore("Name f"), Ops: []FileOp{
				{Op: "rm", Path: "f", Side: 1},
				{Op: "write", Path: "new", Data: "y\n", Side: 2, Mtime: 1700000131},
			}, Expect: Expect{Code: 0}},
		}},
		{Name: "emptied-root-still-aborts-when-other-entries-are-ignored-names", Steps: []Step{
			{Name: "copy f", Ops: []FileOp{{Op: "write", Path: "f", Data: "x\n", Side: 1, Mtime: 1700000002}}, Expect: Expect{Code: 0}},
			{Name: "delete f", Flags: ignore("Name other"), Ops: []FileOp{{Op: "rm", Path: "f", Side: 1}}, Expect: Expect{Code: 3}},
		}},
	}
}

func TestConfirmBigDelIgnoredEntries(t *testing.T) {
	for _, s := range confirmBigDelIgnoredScenarios() {
		t.Run(s.Name, func(t *testing.T) { localLane.run(t, s) })
	}
}

func TestSSHConfirmBigDelIgnoredEntries(t *testing.T) {
	for _, s := range confirmBigDelIgnoredScenarios() {
		t.Run(s.Name, func(t *testing.T) { sshLane.run(t, s) })
	}
}
