package parity

import "testing"

func TestImmutablePaths(t *testing.T) {
	for _, remote := range []bool{false, true} {
		transport := "local"
		if remote {
			transport = "ssh"
		}
		for _, mode := range []string{"directory", "override", "explicit-file"} {
			t.Run(transport+"/"+mode, func(t *testing.T) {
				flags := []string{"-immutable", "Path d"}
				want := "original"
				if mode == "override" {
					flags = append(flags, "-immutablenot", "Path d")
					want = "modified"
				}
				if mode == "explicit-file" {
					flags = append(flags, "-path", "d/f")
					want = "modified"
				}
				s := Scenario{Name: "immutable-" + mode, Init: []FileOp{{Op: "write", Path: "d/f", Data: "original"}, {Op: "write", Path: "d/sub/g", Data: "nested"}, {Op: "write", Path: "d/deleted", Data: "delete me"}}, Steps: []Step{
					{Name: "establish", Flags: []string{"-immutable", "Path d"}, Expect: Expect{Code: 0}},
					{Name: "existing child content", Flags: flags, Ops: []FileOp{{Op: "write", Side: 1, Path: "d/f", Data: "modified"}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "d/f", Kind: "file", Data: want}}},
					{Name: "resume normal detection", Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "d/f", Kind: "file", Data: "modified"}}},
				}}
				if remote {
					RunSSH(t, s)
				} else {
					Run(t, s)
				}
			})
		}
		for _, mode := range []string{"unsynced", "synced", "tolerance"} {
			name, flag, code := "unsynced-time", "-times=false", 0
			mtime := int64(2000)
			if mode == "synced" {
				name, flag, code = "synced-time", "-times=true", 2
			}
			if mode == "tolerance" {
				name, flag, mtime = "timestamp-tolerance", "-times=true", 1001
			}
			t.Run(transport+"/"+name, func(t *testing.T) {
				flags := []string{"-immutable", "Path d", "-confirmbigdel=false", flag}
				checks := []FileCheck{{Side: 1, Path: "d/item", Kind: "absent"}}
				if code == 2 {
					checks[0].Kind, checks[0].Data = "file", "old"
				}
				s := Scenario{Name: name, Init: []FileOp{{Op: "write", Path: "d/item", Data: "old", Mtime: 1000}}, Steps: []Step{{Name: "establish", Flags: flags, Expect: Expect{Code: 0}}, {Name: "revalidate selected timestamp property", Flags: flags, Ops: []FileOp{{Op: "touch", Side: 1, Path: "d/item", Mtime: mtime}, {Op: "rm", Side: 2, Path: "d/item"}}, Expect: Expect{Code: code}, Checks: checks}}}
				if remote {
					RunSSH(t, s)
				} else {
					Run(t, s)
				}
			})
		}
		for _, tc := range []struct {
			name          string
			init, changes []FileOp
			kind, data    string
		}{
			{"symlink-revalidation", []FileOp{{Op: "symlink", Path: "d/item", Data: "old"}}, []FileOp{{Op: "rm", Side: 1, Path: "d/item"}, {Op: "symlink", Side: 1, Path: "d/item", Data: "new"}}, "symlink", "new"},
			{"permission-revalidation", []FileOp{{Op: "write", Path: "d/item", Data: "old"}, {Op: "chmod", Path: "d/item", Mode: 0o644}}, []FileOp{{Op: "chmod", Side: 1, Path: "d/item", Mode: 0o600}}, "file", "old"},
			{"type-revalidation", []FileOp{{Op: "write", Path: "d/item", Data: "old"}}, []FileOp{{Op: "rm", Side: 1, Path: "d/item"}, {Op: "write", Side: 1, Path: "d/item/g", Data: "new"}}, "directory", ""},
			{"subtree-revalidation", []FileOp{{Op: "write", Path: "d/item/g", Data: "old"}}, []FileOp{{Op: "rm", Side: 1, Path: "d/item/g"}}, "directory", ""},
		} {
			t.Run(transport+"/"+tc.name, func(t *testing.T) {
				flags := []string{"-immutable", "Path d", "-confirmbigdel=false"}
				ops := append(append([]FileOp{}, tc.changes...), FileOp{Op: "rm", Side: 2, Path: "d/item"})
				s := Scenario{Name: tc.name, Init: tc.init, Steps: []Step{{Name: "establish", Flags: flags, Expect: Expect{Code: 0}}, {Name: "refuse destructive action on ignored modification", Flags: flags, Ops: ops, Expect: Expect{Code: 2}, Checks: []FileCheck{{Side: 1, Path: "d/item", Kind: tc.kind, Data: tc.data}, {Side: 2, Path: "d/item", Kind: "absent"}}}}}
				if remote {
					RunSSH(t, s)
				} else {
					Run(t, s)
				}
			})
		}
		t.Run(transport+"/children", func(t *testing.T) {
			flags := []string{"-immutable", "Path d", "-immutablenot", "Path d/sub"}
			s := Scenario{Name: "immutable-children", Init: []FileOp{{Op: "write", Path: "d/sub/g", Data: "nested"}, {Op: "write", Path: "d/deleted", Data: "delete me"}, {Op: "symlink", Path: "d/link", Data: "sub/g"}}, Steps: []Step{
				{Name: "establish", Flags: flags, Expect: Expect{Code: 0}},
				{Name: "skip existing children but detect additions and deletions", Flags: flags, Ops: []FileOp{{Op: "write", Side: 1, Path: "d/sub/g", Data: "changed"}, {Op: "write", Side: 1, Path: "d/sub/new", Data: "hidden child"}, {Op: "write", Side: 1, Path: "d/new", Data: "new"}, {Op: "rm", Side: 1, Path: "d/deleted"}, {Op: "rm", Side: 1, Path: "d/link"}, {Op: "symlink", Side: 1, Path: "d/link", Data: "new"}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "d/sub/g", Kind: "file", Data: "nested"}, {Side: 2, Path: "d/sub/new", Kind: "absent"}, {Side: 2, Path: "d/new", Kind: "file", Data: "new"}, {Side: 2, Path: "d/deleted", Kind: "absent"}, {Side: 2, Path: "d/link", Kind: "symlink", Data: "sub/g"}}},
				{Name: "restart retains archived versions", Flags: flags, Expect: Expect{Code: 0}},
				{Name: "disable immutability", Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "d/sub/g", Kind: "file", Data: "changed"}, {Side: 2, Path: "d/sub/new", Kind: "file", Data: "hidden child"}, {Side: 2, Path: "d/link", Kind: "symlink", Data: "new"}}},
			}}
			if remote {
				RunSSH(t, s)
			} else {
				Run(t, s)
			}
		})
	}
}
