package parity

import (
	"strings"
	"testing"
)

// Starter corpus for plan §3 parity checks. Rules referenced from
// CONTRACTS.md.
var corpus = []Scenario{
	{
		Name: "create-one-file",
		Steps: []Step{{
			Name:   "initial sync",
			Ops:    []FileOp{{Op: "write", Path: "f", Data: "hello\n", Side: 1}},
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
			Name:   "sync v1",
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
			Name:   "sync v1",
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
			Name:   "sync v1",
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
			Name:   "sync",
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
			Name:   "sync",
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
			Name:   "sync",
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
			Name:   "sync",
			Flags:  []string{"-times"},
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
			Name:   "sync",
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
			Name:   "sync",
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
	// ---- C-DET-10: -path restricts the run ------------------------------
	{
		Name: "path-subdir-scope",
		Steps: []Step{{
			Name: "seed and full sync",
			Ops: []FileOp{
				{Op: "write", Path: "sub/f", Data: "s1\n", Side: 1},
				{Op: "write", Path: "out", Data: "o1\n", Side: 1},
				{Op: "write", Path: "gone", Data: "g1\n", Side: 1},
			},
			Expect: Expect{Code: 0},
		}, {
			Name: "edit+delete inside and outside; only sub synced",
			Ops: []FileOp{
				{Op: "write", Path: "sub/f", Data: "s2\n", Side: 1},
				{Op: "write", Path: "out", Data: "o2\n", Side: 1},
				{Op: "rm", Path: "gone", Side: 1},
			},
			Flags:  []string{"-path", "sub"},
			Expect: Expect{Code: 0},
		}},
	},
	{
		Name: "path-deep-subdir",
		Steps: []Step{{
			Name: "seed and full sync",
			Ops: []FileOp{
				{Op: "write", Path: "d/e/f", Data: "e1\n", Side: 1},
				{Op: "write", Path: "d/g/h", Data: "g1\n", Side: 1},
			},
			Expect: Expect{Code: 0},
		}, {
			Name: "update inside d/e propagates; outside d/g untouched",
			Ops: []FileOp{
				{Op: "write", Path: "d/e/f", Data: "e2\n", Side: 1},
				{Op: "write", Path: "d/g/h", Data: "g2\n", Side: 1},
			},
			Flags:  []string{"-path", "d/e"},
			Expect: Expect{Code: 0},
		}},
	},
	// ---- C-DET-9: ignorenot rescues from a broader ignore ---------------
	{
		Name: "ignorenot-rescue",
		Steps: []Step{{
			Name: "ignore *.txt except keep.txt; ignored parent wins",
			Ops: []FileOp{
				{Op: "write", Path: "keep.txt", Data: "k\n", Side: 1},
				{Op: "write", Path: "drop.txt", Data: "d\n", Side: 1},
				{Op: "write", Path: "ig/keep.txt", Data: "i\n", Side: 1},
				{Op: "write", Path: "x.md", Data: "x\n", Side: 1},
			},
			Flags: []string{
				"-ignore", "Name *.txt",
				"-ignore", "Path ig",
				"-ignorenot", "Name keep.txt",
			},
			Expect: Expect{Code: 0},
		}},
	},
	// ---- C-DET-5: fastcheck=false refingerprints -------------------------
	{
		Name: "fastcheck-off-refingerprint",
		Init: []FileOp{
			{Op: "write", Path: "f", Data: "same\n", Mtime: 1000},
			{Op: "write", Path: "h", Data: "AA\n", Mtime: 1000},
		},
		Steps: []Step{{
			Name:   "sync",
			Flags:  []string{"-fastcheck=false"},
			Expect: Expect{Code: 0},
		}, {
			// f: identical content + new mtime must NOT propagate.
			// h: new content with identical mtime+size+inode — only a
			// fingerprint can detect it (fastcheck would miss it).
			Name: "same-content touched + same-mtime stealth edit",
			Ops: []FileOp{
				{Op: "write", Path: "f", Data: "same\n", Side: 1, Mtime: 3000},
				{Op: "write", Path: "h", Data: "BB\n", Side: 1, Mtime: 1000},
			},
			Flags:     []string{"-fastcheck=false"},
			Expect:    Expect{Code: 0},
			SnapMtime: []string{"f"},
		}},
	},
	// ---- C-META-2: -times propagates mtimes ------------------------------
	{
		Name: "times-propagates-mtime",
		Steps: []Step{{
			Name: "create with deterministic mtimes",
			Ops: []FileOp{
				{Op: "write", Path: "f", Data: "v1\n", Side: 1, Mtime: 1000},
				{Op: "write", Path: "g", Data: "gg\n", Side: 1, Mtime: 4000},
			},
			Flags:     []string{"-times"},
			Expect:    Expect{Code: 0},
			SnapMtime: []string{"f", "g"},
		}, {
			// f: content+mtime update. g: same content, new mtime —
			// props-only propagation must still move the mtime.
			Name: "content and props-only mtime updates",
			Ops: []FileOp{
				{Op: "write", Path: "f", Data: "v2\n", Side: 1, Mtime: 2000},
				{Op: "write", Path: "g", Data: "gg\n", Side: 1, Mtime: 5000},
			},
			Flags:     []string{"-times"},
			Expect:    Expect{Code: 0},
			SnapMtime: []string{"f", "g"},
		}},
	},
	// ---- C-META-1: perms mask / dontchmod --------------------------------
	{
		Name: "perms-zero-mask",
		Init: []FileOp{
			{Op: "write", Path: "f", Data: "v1\n"},
			{Op: "write", Path: "keep", Data: "k\n"},
		},
		Steps: []Step{{
			Name:   "sync",
			Expect: Expect{Code: 0},
		}, {
			Name: "chmod masked out; content edit still syncs",
			Ops: []FileOp{
				{Op: "chmod", Path: "f", Mode: 0o600, Side: 1},
				{Op: "write", Path: "keep", Data: "k2\n", Side: 1},
			},
			Flags:  []string{"-perms", "0"},
			Expect: Expect{Code: 0},
		}},
	},
	{
		Name: "dontchmod-requires-perms0",
		Init: []FileOp{
			{Op: "write", Path: "f", Data: "v1\n"},
			{Op: "write", Path: "keep", Data: "k\n"},
		},
		Steps: []Step{{
			Name:   "sync",
			Expect: Expect{Code: 0},
		}, {
			// props.ml validatePrefs: dontchmod with perms!=0 is fatal.
			Name:   "dontchmod alone is fatal",
			Ops:    []FileOp{{Op: "chmod", Path: "f", Mode: 0o600, Side: 1}},
			Flags:  []string{"-dontchmod"},
			Expect: Expect{Code: 3},
		}},
	},
	// ---- C-REC-19: demotion back to conflict -----------------------------
	{
		Name: "maxsizethreshold-demote",
		Init: []FileOp{
			{Op: "write", Path: "f", Data: "v1\n"},
			{Op: "write", Path: "keep", Data: "k\n"},
		},
		Steps: []Step{{
			Name:   "sync",
			Expect: Expect{Code: 0},
		}, {
			Name: "update >= threshold is skipped",
			Ops: []FileOp{
				{Op: "write", Path: "f", Data: strings.Repeat("x", 1500) + "\n", Side: 1},
			},
			Flags:  []string{"-maxsizethreshold", "1"},
			Expect: Expect{Code: 1},
		}},
	},
	{
		Name: "nodeletion-b",
		Init: []FileOp{
			{Op: "write", Path: "f", Data: "v1\n"},
			{Op: "write", Path: "keep", Data: "k\n"},
		},
		Steps: []Step{{
			Name:   "sync",
			Expect: Expect{Code: 0},
		}, {
			Name:   "delete on a blocked by nodeletion @B",
			Ops:    []FileOp{{Op: "rm", Path: "f", Side: 1}},
			Flags:  []string{"-nodeletion", "@B"},
			Expect: Expect{Code: 1},
		}},
	},
	{
		Name: "noupdate-b",
		Init: []FileOp{
			{Op: "write", Path: "f", Data: "v1\n"},
			{Op: "write", Path: "g", Data: "g1\n"},
			{Op: "write", Path: "keep", Data: "k\n"},
		},
		Steps: []Step{{
			Name:   "sync",
			Expect: Expect{Code: 0},
		}, {
			// recon.ml:341: noupdate cancels updates AND deletions
			// into the named root.
			Name: "update+delete on a both blocked by noupdate @B",
			Ops: []FileOp{
				{Op: "write", Path: "f", Data: "v2\n", Side: 1},
				{Op: "rm", Path: "g", Side: 1},
			},
			Flags:  []string{"-noupdate", "@B"},
			Expect: Expect{Code: 1},
		}},
	},
	{
		Name: "nocreation-b",
		Init: []FileOp{
			{Op: "write", Path: "keep", Data: "k\n"},
		},
		Steps: []Step{{
			Name:   "sync",
			Expect: Expect{Code: 0},
		}, {
			Name: "creation blocked by nocreation @B; update still syncs",
			Ops: []FileOp{
				{Op: "write", Path: "n", Data: "n\n", Side: 1},
				{Op: "write", Path: "keep", Data: "k2\n", Side: 1},
			},
			Flags:  []string{"-nocreation", "@B"},
			Expect: Expect{Code: 1},
		}},
	},
	// ---- C-DET-7: links=false / follow -----------------------------------
	{
		Name: "links-false-ignored",
		Steps: []Step{{
			Name: "symlink ignored under links=false",
			Ops: []FileOp{
				{Op: "write", Path: "f", Data: "t\n", Side: 1},
				{Op: "symlink", Path: "l", Data: "f", Side: 1},
			},
			Flags:  []string{"-links=false"},
			Expect: Expect{Code: 0},
		}},
	},
	{
		Name: "follow-symlink",
		Steps: []Step{{
			Name: "followed link propagates its target as a file",
			Ops: []FileOp{
				{Op: "write", Path: "f", Data: "t\n", Side: 1},
				{Op: "symlink", Path: "l", Data: "f", Side: 1},
				{Op: "write", Path: "n", Data: "n\n", Side: 1},
			},
			Flags:  []string{"-follow", "Name l"},
			Expect: Expect{Code: 0},
		}},
	},
	// ---- C-DET-8 / C-REC-6: directory props propagation ------------------
	{
		Name: "dir-perm-change",
		Steps: []Step{{
			Name:   "create dir and file",
			Ops:    []FileOp{{Op: "write", Path: "d/inner", Data: "i\n", Side: 1}},
			Expect: Expect{Code: 0},
		}, {
			Name:   "chmod dir on a propagates to b",
			Ops:    []FileOp{{Op: "chmod", Path: "d", Mode: 0o700, Side: 1}},
			Expect: Expect{Code: 0},
		}},
	},
	// ---- C-REC-17: force/prefer with explicit @B root --------------------
	{
		Name: "force-b",
		Init: []FileOp{
			{Op: "write", Path: "f", Data: "v1\n"},
			{Op: "write", Path: "keep", Data: "k\n"},
		},
		Steps: []Step{{
			Name:   "sync",
			Expect: Expect{Code: 0},
		}, {
			Name: "edit both, force @B",
			Ops: []FileOp{
				{Op: "write", Path: "f", Data: "a2\n", Side: 1},
				{Op: "write", Path: "f", Data: "b2\n", Side: 2},
			},
			Flags:  []string{"-force", "@B"},
			Expect: Expect{Code: 0},
		}},
	},
	{
		Name: "prefer-root-b",
		Init: []FileOp{
			{Op: "write", Path: "f", Data: "v1\n"},
			{Op: "write", Path: "keep", Data: "k\n"},
		},
		Steps: []Step{{
			Name:   "sync",
			Expect: Expect{Code: 0},
		}, {
			Name: "conflict resolved by prefer @B",
			Ops: []FileOp{
				{Op: "write", Path: "f", Data: "a2\n", Side: 1},
				{Op: "write", Path: "f", Data: "b2\n", Side: 2},
			},
			Flags:  []string{"-prefer", "@B"},
			Expect: Expect{Code: 0},
		}},
	},
	// ---- C-XFER-3: copyonconflict ----------------------------------------
	{
		Name: "copyonconflict-prefer",
		Init: []FileOp{
			{Op: "write", Path: "f", Data: "v1\n"},
			{Op: "write", Path: "keep", Data: "k\n"},
		},
		Steps: []Step{{
			Name:   "sync",
			Expect: Expect{Code: 0},
		}, {
			// Loser's content is preserved as "f (conflict_on_<date>)".
			Name: "prefer @B leaves conflict copy on loser",
			Ops: []FileOp{
				{Op: "write", Path: "f", Data: "a2\n", Side: 1},
				{Op: "write", Path: "f", Data: "b2\n", Side: 2},
			},
			Flags:  []string{"-prefer", "@B", "-copyonconflict"},
			Expect: Expect{Code: 0},
		}},
	},
}

func TestCorpus(t *testing.T) {
	for _, s := range corpus {
		t.Run(s.Name, func(t *testing.T) { localLane.run(t, s) })
	}
}

var sshCorpus = []Scenario{
	{
		Name: "ssh-create-one-file",
		Steps: []Step{{
			Name:   "initial push a->ssh-b",
			Ops:    []FileOp{{Op: "write", Path: "f", Data: "hello\n", Side: 1}},
			Expect: Expect{Code: 0},
		}, {
			Name:   "noop second run",
			Expect: Expect{Code: 0},
		}},
	},
	{
		Name: "ssh-pull-update",
		Init: []FileOp{{Op: "write", Path: "f", Data: "v1\n"}},
		Steps: []Step{{
			Name:   "sync v1",
			Expect: Expect{Code: 0},
		}, {
			Name:   "edit on remote side, pull back",
			Ops:    []FileOp{{Op: "write", Path: "f", Data: "v2\n", Side: 2}},
			Expect: Expect{Code: 0},
		}},
	},
	{
		Name: "ssh-subdir-and-delete",
		Steps: []Step{{
			Name: "create tree + file on a",
			Ops: []FileOp{
				{Op: "write", Path: "d/e/f", Data: "deep\n", Side: 1},
				{Op: "write", Path: "gone", Data: "x\n", Side: 1},
				{Op: "write", Path: "stay", Data: "k\n", Side: 1},
			},
			Expect: Expect{Code: 0},
		}, {
			Name:   "delete on a, propagates over ssh",
			Ops:    []FileOp{{Op: "rm", Path: "gone", Side: 1}},
			Expect: Expect{Code: 0},
		}},
	},
}

func TestSSHCorpus(t *testing.T) {
	for _, s := range sshCorpus {
		t.Run(s.Name, func(t *testing.T) { sshLane.run(t, s) })
	}
}
