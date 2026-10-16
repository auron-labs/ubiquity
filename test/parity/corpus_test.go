package parity

import "testing"

// Starter corpus for plan §3 parity checks. Rules referenced from
// CONTRACTS.md.
var corpus = []Scenario{
	{
		Name: "create-one-file",
		Steps: []Step{{
			Name: "initial sync",
			Ops:  []FileOp{{Op: "write", Path: "f", Data: "hello\n", Side: 1}},
			Expect: Expect{Code: 0},
		}, {
			Name:   "noop second run",
			Expect: Expect{Code: 0},
		}},
	},
	{
		Name: "update-b→a",
		Init: []FileOp{{Op: "write", Path: "f", Data: "v1\n"}},
		Steps: []Step{{
			Name: "sync v1",
			Expect: Expect{Code: 0},
		}, {
			Name:   "edit on b",
			Ops:    []FileOp{{Op: "write", Path: "f", Data: "v2\n", Side: 2}},
			Expect: Expect{Code: 0},
		}},
	},
	{
		Name: "conflict-both-edited",
		Init: []FileOp{{Op: "write", Path: "f", Data: "v1\n"}},
		Steps: []Step{{
			Name: "sync v1",
			Expect: Expect{Code: 0},
		}, {
			Name: "edit both differently",
			Ops: []FileOp{
				{Op: "write", Path: "f", Data: "a2\n", Side: 1},
				{Op: "write", Path: "f", Data: "b2\n", Side: 2},
			},
			Expect: Expect{Code: 1},
		}},
	},
	{
		Name: "identical-both-edited",
		Init: []FileOp{{Op: "write", Path: "f", Data: "v1\n"}},
		Steps: []Step{{
			Name: "sync v1",
			Expect: Expect{Code: 0},
		}, {
			Name: "same edit both",
			Ops: []FileOp{
				{Op: "write", Path: "f", Data: "same\n", Side: 1},
				{Op: "write", Path: "f", Data: "same\n", Side: 2},
			},
			Expect: Expect{Code: 0},
		}},
	},
	{
		Name: "delete-with-survivor",
		Init: []FileOp{
			{Op: "write", Path: "f", Data: "doomed\n"},
			{Op: "write", Path: "keep", Data: "stay\n"},
		},
		Steps: []Step{{
			Name: "sync",
			Expect: Expect{Code: 0},
		}, {
			Name:   "delete f on a",
			Ops:    []FileOp{{Op: "rm", Path: "f", Side: 1}},
			Expect: Expect{Code: 0},
		}},
	},
	{
		Name: "empty-root-abort",
		Init: []FileOp{{Op: "write", Path: "only", Data: "x\n"}},
		Steps: []Step{{
			Name: "sync",
			Expect: Expect{Code: 0},
		}, {
			Name:   "delete the only file",
			Ops:    []FileOp{{Op: "rm", Path: "only", Side: 1}},
			Expect: Expect{Code: 3},
		}},
	},
	{
		Name: "delete-vs-modify",
		Init: []FileOp{
			{Op: "write", Path: "f", Data: "v1\n"},
			{Op: "write", Path: "keep", Data: "k\n"},
		},
		Steps: []Step{{
			Name: "sync",
			Expect: Expect{Code: 0},
		}, {
			Name: "delete on a, modify on b",
			Ops: []FileOp{
				{Op: "rm", Path: "f", Side: 1},
				{Op: "write", Path: "f", Data: "v2\n", Side: 2},
			},
			Expect: Expect{Code: 1},
		}},
	},
	{
		Name: "subdir-tree",
		Steps: []Step{{
			Name: "create tree on a",
			Ops: []FileOp{
				{Op: "write", Path: "d/e/f", Data: "deep\n", Side: 1},
				{Op: "write", Path: "d/g", Data: "sib\n", Side: 1},
			},
			Expect: Expect{Code: 0},
		}},
	},
	{
		Name: "symlink",
		Steps: []Step{{
			Name: "link on a",
			Ops: []FileOp{
				{Op: "write", Path: "f", Data: "t\n", Side: 1},
				{Op: "symlink", Path: "l", Data: "f", Side: 1},
			},
			Expect: Expect{Code: 0},
		}},
	},
	{
		Name: "prefer-newer",
		Init: []FileOp{
			{Op: "write", Path: "f", Data: "v1\n", Mtime: 1000},
			{Op: "write", Path: "keep", Data: "k\n"},
		},
		Steps: []Step{{
			Name: "sync",
			Flags: []string{"-times"},
			Expect: Expect{Code: 0},
		}, {
			Name: "edit both, b newer",
			Ops: []FileOp{
				{Op: "write", Path: "f", Data: "a2\n", Side: 1, Mtime: 2000},
				{Op: "write", Path: "f", Data: "b2\n", Side: 2, Mtime: 3000},
			},
			Flags:  []string{"-times", "-prefer", "newer"},
			Expect: Expect{Code: 0},
		}},
	},
	{
		Name: "ignore-pattern",
		Steps: []Step{{
			Name: "files, one ignored",
			Ops: []FileOp{
				{Op: "write", Path: "keep.txt", Data: "k\n", Side: 1},
				{Op: "write", Path: "skip.log", Data: "s\n", Side: 1},
			},
			Flags:  []string{"-ignore", "Name *.log"},
			Expect: Expect{Code: 0},
		}},
	},
	{
		Name: "props-only-change",
		Init: []FileOp{
			{Op: "write", Path: "f", Data: "v1\n"},
			{Op: "write", Path: "keep", Data: "k\n"},
		},
		Steps: []Step{{
			Name: "sync",
			Expect: Expect{Code: 0},
		}, {
			Name:   "chmod on a only",
			Ops:    []FileOp{{Op: "chmod", Path: "f", Mode: 0o600, Side: 1}},
			Expect: Expect{Code: 0},
		}},
	},
	{
		Name: "force-direction",
		Init: []FileOp{
			{Op: "write", Path: "f", Data: "v1\n"},
			{Op: "write", Path: "keep", Data: "k\n"},
		},
		Steps: []Step{{
			Name: "sync",
			Expect: Expect{Code: 0},
		}, {
			Name: "edit both, force a",
			Ops: []FileOp{
				{Op: "write", Path: "f", Data: "a2\n", Side: 1},
				{Op: "write", Path: "f", Data: "b2\n", Side: 2},
			},
			Flags:  []string{"-force", "@A"},
			Expect: Expect{Code: 0},
		}},
	},
}

func TestCorpus(t *testing.T) {
	for _, s := range corpus {
		t.Run(s.Name, func(t *testing.T) { Run(t, s) })
	}
}
