package parity

import (
	"strings"
	"testing"
)

func TestLiveXattrs(t *testing.T) {
	for _, remote := range []bool{false, true} {
		transport := "local"
		if remote {
			transport = "ssh"
		}
		run := func(t *testing.T, s Scenario) {
			if remote {
				RunSSH(t, s)
			} else {
				Run(t, s)
			}
		}
		t.Run(transport+"/profile-default-filters", func(t *testing.T) {
			s := Scenario{Name: "xattr-profile-defaults", Profiles: &ProfileFixture{Reference: "xattrs = true\nxattrignore = Path keep\n", Port: "xattrs = true\nxattrignore = new Listing { \"Path keep\" }\n"}, Steps: []Step{{Name: "profile rules retain namespace defaults", Ops: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "payload"}, {Op: "xattr", Side: 1, Path: "f", Attr: "user.keep", Data: "ignored"}, {Op: "xattr", Side: 1, Path: "f", Attr: "user.other", Data: "selected"}, {Op: "acl", Side: 1, Path: "f", Data: "u:65534:r--"}}, Expect: Expect{Code: 0}, SnapXattrs: []string{"f"}}}}
			run(t, s)
		})
		t.Run(transport+"/namespace-marker-name", func(t *testing.T) {
			s := Scenario{Name: "xattr-namespace-marker", Steps: []Step{
				{Name: "Linux namespace-marker conversion", Flags: []string{"-xattrs"}, Ops: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "payload"}, {Op: "xattr", Side: 1, Path: "f", Attr: "user.!literal", Data: "marker"}, {Op: "xattr", Side: 1, Path: "f", Attr: "user.good", Data: "ordinary"}}, Expect: Expect{Code: 0}, SnapXattrs: []string{"f"}},
				{Name: "restart exposes unsupported attribute destination", Flags: []string{"-xattrs"}, Expect: Expect{Code: 2, Items: decisionCount(1)}, SnapXattrs: []string{"f"}},
				{Name: "remove namespace-marker attribute and resolve", Flags: []string{"-xattrs", "-prefer", "@A"}, Ops: []FileOp{{Op: "rmxattr", Side: 1, Path: "f", Attr: "user.!literal"}}, Expect: Expect{Code: 0}, SnapXattrs: []string{"f"}},
				{Name: "restart after recovery", Flags: []string{"-xattrs"}, Expect: Expect{Code: 0, Items: decisionCount(0)}, SnapXattrs: []string{"f"}},
			}}
			run(t, s)
		})
		t.Run(transport+"/file-lifecycle", func(t *testing.T) {
			flags := []string{"-xattrs"}
			s := Scenario{Name: "xattr-file-lifecycle", Steps: []Step{
				{Name: "copy initial binary and empty attributes", Flags: flags, Ops: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "payload"}, {Op: "xattr", Side: 1, Path: "f", Attr: "user.keep", Data: "\x00\xffbinary"}, {Op: "xattr", Side: 1, Path: "f", Attr: "user.empty", Data: ""}}, Expect: Expect{Code: 0}},
				{Name: "restart", Flags: flags, Expect: Expect{Code: 0, Items: decisionCount(0)}},
				{Name: "attribute-only update", Flags: flags, Ops: []FileOp{{Op: "xattr", Side: 2, Path: "f", Attr: "user.keep", Data: strings.Repeat("large-value", 100)}}, Expect: Expect{Code: 0}},
				{Name: "remove selected attribute", Flags: flags, Ops: []FileOp{{Op: "rmxattr", Side: 1, Path: "f", Attr: "user.empty"}}, Expect: Expect{Code: 0}},
				{Name: "restart after deletion", Flags: flags, Expect: Expect{Code: 0, Items: decisionCount(0)}},
			}}
			for i := range s.Steps {
				s.Steps[i].SnapXattrs = []string{"f"}
			}
			run(t, s)
		})
		t.Run(transport+"/write-failure-retry", func(t *testing.T) {
			flags := []string{"-xattrs", "-perms", "0", "-dontchmod"}
			s := Scenario{Name: "xattr-write-failure", Init: []FileOp{{Op: "write", Path: "f", Data: "payload"}, {Op: "xattr", Path: "f", Attr: "user.keep", Data: "old"}}, Steps: []Step{
				{Name: "establish", Flags: flags, Expect: Expect{Code: 0}},
				{Name: "reject unwritable destination attribute update", Flags: flags, Ops: []FileOp{{Op: "chmod", Side: 2, Path: "f", Mode: 0o400}, {Op: "xattr", Side: 1, Path: "f", Attr: "user.keep", Data: "new"}}, Expect: Expect{Code: 2}, Checks: []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "payload"}}},
				{Name: "retry still sees unarchived attribute change", Flags: flags, Ops: []FileOp{{Op: "chmod", Side: 2, Path: "f", Mode: 0o600}}, Expect: Expect{Code: 0}},
				{Name: "restart after successful retry", Flags: flags, Expect: Expect{Code: 0, Items: decisionCount(0)}},
			}}
			for i := range s.Steps {
				s.Steps[i].SnapXattrs = []string{"f"}
			}
			run(t, s)
		})
		t.Run(transport+"/read-only-staging", func(t *testing.T) {
			s := Scenario{Name: "xattr-readonly", Steps: []Step{
				{Name: "attributes precede final read-only permissions", Flags: []string{"-xattrs"}, Ops: []FileOp{{Op: "write", Side: 1, Path: "d/f", Data: "payload"}, {Op: "xattr", Side: 1, Path: "d/f", Attr: "user.keep", Data: "file"}, {Op: "xattr", Side: 1, Path: "d", Attr: "user.keep", Data: "directory"}, {Op: "chmod", Side: 1, Path: "d/f", Mode: 0o400}, {Op: "chmod", Side: 1, Path: "d", Mode: 0o500}}, Expect: Expect{Code: 0}, SnapXattrs: []string{"d", "d/f"}},
				{Name: "restart", Flags: []string{"-xattrs"}, Expect: Expect{Code: 0, Items: decisionCount(0)}, SnapXattrs: []string{"d", "d/f"}},
			}}
			run(t, s)
		})
		t.Run(transport+"/explicit-acl-xattr", func(t *testing.T) {
			flags := []string{"-xattrs", "-xattrignorenot", "Path !system.posix_acl_*"}
			s := Scenario{Name: "xattr-acl-override", Steps: []Step{{Name: "explicit namespace override", Flags: flags, Ops: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "payload"}, {Op: "acl", Side: 1, Path: "f", Data: "u:65534:rw-"}}, Expect: Expect{Code: 0}, SnapXattrs: []string{"f"}}, {Name: "restart", Flags: flags, Expect: Expect{Code: 0, Items: decisionCount(0)}, SnapXattrs: []string{"f"}}}}
			run(t, s)
		})
		t.Run(transport+"/followed-target", func(t *testing.T) {
			flags := []string{"-xattrs", "-follow", "Name link", "-ignore", "Path real"}
			s := Scenario{Name: "xattr-followed-target", Steps: []Step{
				{Name: "copy followed file attributes", Flags: flags, Ops: []FileOp{{Op: "write", Side: 1, Path: "real", Data: "payload"}, {Op: "xattr", Side: 1, Path: "real", Attr: "user.keep", Data: "target"}, {Op: "symlink", Side: 1, Path: "link", Data: "real"}}, Expect: Expect{Code: 0}},
				{Name: "attribute-only target update", Flags: flags, Ops: []FileOp{{Op: "xattr", Side: 1, Path: "real", Attr: "user.keep", Data: "new target"}}, Expect: Expect{Code: 0}},
				{Name: "restart", Flags: flags, Expect: Expect{Code: 0, Items: decisionCount(0)}},
			}}
			for i := range s.Steps {
				s.Steps[i].SnapXattrs = []string{"link"}
			}
			run(t, s)
		})
		t.Run(transport+"/merge-preserves-properties", func(t *testing.T) {
			flags := []string{"-xattrs", "-merge", "Name f -> cp CURRENT1 NEW", "-confirmmerge=false"}
			s := Scenario{Name: "xattr-merge", Init: []FileOp{{Op: "write", Path: "f", Data: "base"}, {Op: "xattr", Path: "f", Attr: "user.keep", Data: "original attribute"}}, Steps: []Step{
				{Name: "establish", Flags: flags, Expect: Expect{Code: 0}},
				{Name: "merge file contents", Flags: flags, Ops: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "left"}, {Op: "write", Side: 2, Path: "f", Data: "right"}}, Expect: Expect{Code: 0}},
				{Name: "restart", Flags: flags, Expect: Expect{Code: 0, Items: decisionCount(0)}},
			}}
			for i := range s.Steps {
				s.Steps[i].SnapXattrs = []string{"f"}
			}
			run(t, s)
		})
		t.Run(transport+"/directories", func(t *testing.T) {
			flags := []string{"-xattrs"}
			s := Scenario{Name: "xattr-directories", Steps: []Step{
				{Name: "copy subtree attributes", Flags: flags, Ops: []FileOp{{Op: "write", Side: 1, Path: "d/f", Data: "payload"}, {Op: "xattr", Side: 1, Path: "d", Attr: "user.dir", Data: "directory"}, {Op: "xattr", Side: 1, Path: "d/f", Attr: "user.child", Data: "child"}}, Expect: Expect{Code: 0}},
				{Name: "restart", Flags: flags, Expect: Expect{Code: 0, Items: decisionCount(0)}},
				{Name: "directory property update", Flags: flags, Ops: []FileOp{{Op: "xattr", Side: 2, Path: "d", Attr: "user.dir", Data: "changed"}}, Expect: Expect{Code: 0}},
			}}
			for i := range s.Steps {
				s.Steps[i].SnapXattrs = []string{"d", "d/f"}
			}
			run(t, s)
		})
		t.Run(transport+"/conflict", func(t *testing.T) {
			flags := []string{"-xattrs"}
			s := Scenario{Name: "xattr-conflict", Init: []FileOp{{Op: "write", Path: "f", Data: "payload"}, {Op: "xattr", Path: "f", Attr: "user.keep", Data: "old"}}, Steps: []Step{
				{Name: "establish", Flags: flags, Expect: Expect{Code: 0}},
				{Name: "both sides change attributes", Flags: flags, Ops: []FileOp{{Op: "xattr", Side: 1, Path: "f", Attr: "user.keep", Data: "left"}, {Op: "xattr", Side: 2, Path: "f", Attr: "user.keep", Data: "right"}}, Expect: Expect{Code: 1}},
				{Name: "prefer left attributes", Flags: []string{"-xattrs", "-prefer", "@A"}, Expect: Expect{Code: 0}},
				{Name: "restart", Flags: flags, Expect: Expect{Code: 0, Items: decisionCount(0)}},
			}}
			for i := range s.Steps {
				s.Steps[i].SnapXattrs = []string{"f"}
			}
			run(t, s)
		})
		for _, enabled := range []bool{false, true} {
			name, flags := "disabled", []string{"-xattrs=false"}
			if enabled {
				name, flags = "filters", []string{"-xattrs", "-xattrignore", "Path *", "-xattrignorenot", "Path keep"}
			}
			t.Run(transport+"/"+name, func(t *testing.T) {
				s := Scenario{Name: "xattr-" + name, Init: []FileOp{{Op: "write", Path: "f", Data: "payload"}, {Op: "xattr", Path: "f", Attr: "user.keep", Data: "old"}, {Op: "xattr", Path: "f", Attr: "user.drop", Data: "unchanged"}}, Steps: []Step{
					{Name: "establish", Flags: flags, Expect: Expect{Code: 0}},
					{Name: "selected and ignored changes", Flags: flags, Ops: []FileOp{{Op: "xattr", Side: 1, Path: "f", Attr: "user.keep", Data: "new"}, {Op: "xattr", Side: 1, Path: "f", Attr: "user.drop", Data: "ignored"}}, Expect: Expect{Code: 0}},
					{Name: "content replacement with ignored attributes", Flags: flags, Ops: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "new payload"}}, Expect: Expect{Code: 0}},
					{Name: "restart", Flags: flags, Expect: Expect{Code: 0, Items: decisionCount(0)}},
				}}
				for i := range s.Steps {
					s.Steps[i].SnapXattrs = []string{"f"}
				}
				run(t, s)
			})
		}
	}
}
