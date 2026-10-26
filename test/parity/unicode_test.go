package parity

import (
	"strings"
	"testing"
)

func TestUnicodeFilenames(t *testing.T) {
	for _, remote := range []bool{false, true} {
		transport := "local"
		if remote {
			transport = "ssh"
		}
		for _, tc := range []struct {
			name, left, right string
			conflict          bool
		}{
			{"canonical", "É.txt", "e\u0301.txt", true},
			{"supplementary", "𐐀.txt", "𐐨.txt", false},
			{"sharp-s", "ß.txt", "ss.txt", false},
		} {
			t.Run(transport+"/"+tc.name, func(t *testing.T) {
				code := 0
				if tc.conflict {
					code = 1
				}
				s := Scenario{Name: tc.name, Steps: []Step{{Name: "compare using pinned Unicode tables", Flags: []string{"-ignorecase=true", "-unicode=true"}, Ops: []FileOp{{Op: "write", Side: 1, Path: tc.left, Data: "left"}, {Op: "write", Side: 2, Path: tc.right, Data: "right"}}, Expect: Expect{Code: code}}}}
				if remote {
					RunSSH(t, s)
				} else {
					Run(t, s)
				}
			})
		}
		for _, latin1 := range []bool{false, true} {
			name, unicode, src, dst := "composition", "true", "d/e\u0301.txt", "d/é.txt"
			if latin1 {
				name, unicode, src, dst = "raw-bytes", "false", "d/\xff.txt", "d/\xff.txt"
			}
			t.Run(transport+"/"+name, func(t *testing.T) {
				s := Scenario{Name: name, Steps: []Step{{Name: "copy new subtree", Flags: []string{"-ignorecase=true", "-unicode=" + unicode}, Ops: []FileOp{{Op: "write", Side: 1, Path: src, Data: "payload"}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: dst, Kind: "file", Data: "payload"}}}, {Name: "restart", Flags: []string{"-ignorecase=true", "-unicode=" + unicode}, Expect: Expect{Code: 0}}}}
				if remote {
					RunSSH(t, s)
				} else {
					Run(t, s)
				}
			})
		}
		for _, tc := range []struct {
			name, unicode, left, right string
			code                       int
		}{
			{"latin1-fold", "false", "\xc0.txt", "\xe0.txt", 1},
			{"invalid-unicode", "true", "\xff.txt", "keep", 1},
		} {
			t.Run(transport+"/"+tc.name, func(t *testing.T) {
				s := Scenario{Name: tc.name, Steps: []Step{{Name: "validate filename mode", Flags: []string{"-ignorecase=true", "-unicode=" + tc.unicode}, Ops: []FileOp{{Op: "write", Side: 1, Path: tc.left, Data: "left"}, {Op: "write", Side: 2, Path: tc.right, Data: "right"}}, Expect: Expect{Code: tc.code}, Checks: []FileCheck{{Side: 1, Path: tc.left, Kind: "file", Data: "left"}, {Side: 2, Path: tc.right, Kind: "file", Data: "right"}}}}}
				if remote {
					RunSSH(t, s)
				} else {
					Run(t, s)
				}
			})
		}
		for _, tc := range []struct{ name, pattern, path, kind string }{
			{"byte-wildcard-three", "Name ???", "É", "absent"},
			{"byte-wildcard-two", "Name ??", "É", "file"},
			{"normalized-literal", "Name é", "e\u0301", "absent"},
		} {
			t.Run(transport+"/"+tc.name, func(t *testing.T) {
				s := Scenario{Name: tc.name, Steps: []Step{{Name: "match normalized bytes", Flags: []string{"-ignorecase=true", "-unicode=true", "-ignore", tc.pattern}, Ops: []FileOp{{Op: "write", Side: 1, Path: tc.path, Data: "payload"}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: tc.path, Kind: tc.kind, Data: "payload"}}}}}
				if remote {
					RunSSH(t, s)
				} else {
					Run(t, s)
				}
			})
		}
		t.Run(transport+"/long-multibyte", func(t *testing.T) {
			path := strings.Repeat("x", 119) + "é.txt"
			s := Scenario{Name: "long-multibyte", Steps: []Step{{Name: "transfer with truncated temporary basename", Ops: []FileOp{{Op: "write", Side: 1, Path: path, Data: "payload"}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: path, Kind: "file", Data: "payload"}}}}}
			if remote {
				RunSSH(t, s)
			} else {
				Run(t, s)
			}
		})
		t.Run(transport+"/raw-link-target", func(t *testing.T) {
			s := Scenario{Name: "raw-link-target", Steps: []Step{{Name: "preserve filename bytes and reserved prefix", Flags: []string{"-ignorecase=true", "-unicode=false"}, Ops: []FileOp{
				{Op: "write", Side: 1, Path: "\xff.txt", Data: "raw"},
				{Op: "write", Side: 1, Path: "~unison-bytes:literal", Data: "literal"},
				{Op: "symlink", Side: 1, Path: "link", Data: "\xff.txt"},
			}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "\xff.txt", Kind: "file", Data: "raw"}, {Side: 2, Path: "~unison-bytes:literal", Kind: "file", Data: "literal"}, {Side: 2, Path: "link", Kind: "symlink", Data: "\xff.txt"}}}, {Name: "reload raw symlink archive", Flags: []string{"-ignorecase=true", "-unicode=false"}, Expect: Expect{Code: 0}}}}
			if remote {
				RunSSH(t, s)
			} else {
				Run(t, s)
			}
		})
	}
}
