// SPDX-License-Identifier: GPL-3.0-or-later
// Adapted from Unison src/test.ml, Copyright 1999-2020 Benjamin C. Pierce.
// See LICENSE.upstream.
package testcases

func UnsafeFastcheck() Scenario {
	return Scenario{Name: "fastercheckUNSAFE-1", Steps: []Step{
		{Name: "same-size conflicting creations", Flags: []string{"-fastercheckUNSAFE"}, Ops: []FileOp{{Op: "write", Path: "x", Data: "foo", Side: 1}, {Op: "write", Path: "x", Data: "bar", Side: 2}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 1, Path: "x", Kind: "file", Data: "foo"}, {Side: 2, Path: "x", Kind: "file", Data: "bar"}}},
		{Name: "length-changing edit", Flags: []string{"-fastercheckUNSAFE"}, Ops: []FileOp{{Op: "write", Path: "x", Data: "newcontents", Side: 1}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "x", Kind: "file", Data: "newcontents"}}},
		{Name: "reset both replicas", Flags: []string{"-fastercheckUNSAFE"}, Ops: []FileOp{{Op: "rm", Path: "x"}}, Expect: Expect{Code: 0, Items: count(0)}},
		{Name: "same-size initial versions again", Flags: []string{"-fastercheckUNSAFE"}, Ops: []FileOp{{Op: "write", Path: "x", Data: "foo", Side: 1, Mtime: 1000}, {Op: "write", Path: "x", Data: "bar", Side: 2, Mtime: 1000}}, Expect: Expect{Code: 0, Items: count(0)}},
		{Name: "same-size edit must propagate", Flags: []string{"-fastercheckUNSAFE"}, Ops: []FileOp{{Op: "write", Path: "x", Data: "f00", Side: 1, Mtime: 3000}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 1, Path: "x", Kind: "file", Data: "f00"}, {Side: 2, Path: "x", Kind: "file", Data: "f00"}}},
		{Name: "reset for unilateral creation", Flags: []string{"-fastercheckUNSAFE"}, Ops: []FileOp{{Op: "rm", Path: "x"}}, Expect: Expect{Code: 0, Items: count(0)}},
		{Name: "creation still propagates", Flags: []string{"-fastercheckUNSAFE"}, Ops: []FileOp{{Op: "write", Path: "x", Data: "foo", Side: 1}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "x", Kind: "file", Data: "foo"}}},
	}}
}
