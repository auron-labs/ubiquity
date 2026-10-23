// SPDX-License-Identifier: GPL-3.0-or-later
// Adapted from Unison src/test.ml, Copyright 1999-2020 Benjamin C. Pierce.
// See LICENSE.upstream.
package parity

import (
	"fmt"
	"testing"
)

func TestBackupXattrParity(t *testing.T) {
	flags := []string{"-backup", "Name *", "-backuploc", "local", "-xattrs"}
	Run(t, Scenario{
		Name: "backup-preserves-existing-xattrs",
		Init: []FileOp{{Op: "write", Path: "f", Data: "original"}, {Op: "xattr", Path: "f", Attr: "user.backup", Data: "retained"}},
		Steps: []Step{
			{Name: "seed", Flags: flags, Expect: Expect{Code: 0}},
			{Name: "overwrite b", Flags: flags, Ops: []FileOp{{Op: "write", Path: "f", Data: "replacement", Side: 1}}, Expect: Expect{Code: 0}},
			{Name: "overwrite a", Flags: flags, Ops: []FileOp{{Op: "write", Path: "f", Data: "final", Side: 2}}, Expect: Expect{Code: 0}, SnapXattrs: []string{".bak.0.f"}, Checks: []FileCheck{{Side: 1, Path: ".bak.0.f", Kind: "file", Data: "replacement"}, {Side: 2, Path: ".bak.0.f", Kind: "file", Data: "original"}}},
		},
	})
}

func upstreamBackupScenarios(remote bool) []Scenario {
	flags := []string{"-backup", "Name *", "-confirmbigdel=false"}
	var scenarios []Scenario
	if remote {
		scenarios = append(scenarios, Scenario{Name: "backups-1-remote-location", Steps: []Step{
			{Name: "empty", Flags: flags, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 3, Path: ".", Kind: "absent"}, {Side: 5, Path: ".", Kind: "absent"}}},
			{Name: "creation needs no old-version backup", Flags: flags, Ops: []FileOp{{Op: "write", Path: "test.txt", Data: "1", Side: 1, Mtime: 1000}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 3, Path: ".", Kind: "absent"}, {Side: 5, Path: ".", Kind: "absent"}}},
			{Name: "old version stays on overwritten host", Flags: flags, Ops: []FileOp{{Op: "write", Path: "test.txt", Data: "2", Side: 1, Mtime: 2000}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 3, Path: ".", Kind: "absent"}, {Side: 5, Path: "test.txt", Kind: "file", Data: "1"}}},
		}})
	} else {
		scenarios = append(scenarios, Scenario{Name: "backups-1-delete-and-recreate", Steps: []Step{
			{Name: "create file and directory", Flags: flags, Ops: []FileOp{{Op: "write", Path: "x", Data: "foo", Side: 1}, {Op: "write", Path: "d/a", Data: "barr", Side: 1}}, Expect: Expect{Code: 0}},
			{Name: "delete both", Flags: flags, Ops: []FileOp{{Op: "rm", Path: "x", Side: 1}, {Op: "rm", Path: "d", Side: 1}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 3, Path: "x", Kind: "file", Data: "foo"}, {Side: 3, Path: "d/a", Kind: "file", Data: "barr"}}},
			{Name: "recreate", Flags: flags, Ops: []FileOp{{Op: "write", Path: "x", Data: "FOO", Side: 1}, {Op: "write", Path: "d/a", Data: "BARR", Side: 1}}, Expect: Expect{Code: 0}},
			{Name: "delete again and retain both generations", Flags: flags, Ops: []FileOp{{Op: "rm", Path: "x", Side: 1}, {Op: "rm", Path: "d", Side: 1}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 3, Path: "x", Kind: "file", Data: "FOO"}, {Side: 3, Path: "d/a", Kind: "file", Data: "BARR"}, {Side: 3, Path: ".bak.1.x", Kind: "file", Data: "foo"}, {Side: 3, Path: ".bak.1.d/a", Kind: "file", Data: "barr"}}},
		}})
	}
	local := append(append([]string{}, flags...), "-backuploc", "local")
	for _, legacy := range []bool{false, true} {
		selected := []string{"-backup", "Name *", "-backupnot", "Name skip", "-backuploc", "local"}
		name := "backup-selection-and-exclusion"
		if legacy {
			selected, name = []string{"-backups"}, "backup-legacy-translation"
		}
		step := Step{Name: "overwrite", Flags: selected, Ops: []FileOp{{Op: "write", Path: "keep", Data: "new contents", Side: 1}, {Op: "write", Path: "skip", Data: "new contents", Side: 1}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: ".bak.0.keep", Kind: "file", Data: "old"}}}
		if !legacy {
			step.Checks = append(step.Checks, FileCheck{Side: 2, Path: ".bak.0.skip", Kind: "absent"})
		}
		seed := Step{Name: "seed", Flags: selected, Expect: Expect{Code: 0}}
		if legacy && !remote {
			// initBackupsRoot runs twice in the same process for local roots.
			seed.Expect.Code, step.Expect.Code = 3, 3
			step.Checks = []FileCheck{{Side: 2, Path: "keep", Kind: "file", Data: "old"}, {Side: 2, Path: ".bak.0.keep", Kind: "absent"}}
		}
		scenarios = append(scenarios, Scenario{Name: name, Init: []FileOp{{Op: "write", Path: "keep", Data: "old"}, {Op: "write", Path: "skip", Data: "old"}}, Steps: []Step{seed, step}})
	}
	scenarios = append(scenarios, Scenario{Name: "backups-2-delete-file-and-directory", Steps: []Step{
		{Name: "create", Flags: local, Ops: []FileOp{{Op: "write", Path: "x", Data: "foo", Side: 1}, {Op: "write", Path: "d/a", Data: "barr", Side: 1}}, Expect: Expect{Code: 0}},
		{Name: "delete", Flags: local, Ops: []FileOp{{Op: "rm", Path: "x", Side: 1}, {Op: "rm", Path: "d", Side: 1}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: ".bak.0.x", Kind: "file", Data: "foo"}, {Side: 2, Path: ".bak.0.d/a", Kind: "file", Data: "barr"}, {Side: 2, Path: "x", Kind: "absent"}, {Side: 2, Path: "d", Kind: "absent"}}},
	}}, Scenario{Name: "backups-2a-do-not-sync-backup-files", Steps: []Step{
		{Name: "create", Flags: local, Ops: []FileOp{{Op: "write", Path: "foo", Data: "1", Side: 1, Mtime: 1000}}, Expect: Expect{Code: 0}},
		{Name: "overwrite", Flags: local, Ops: []FileOp{{Op: "write", Path: "foo", Data: "2", Side: 1, Mtime: 2000}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 1, Path: ".bak.0.foo", Kind: "absent"}, {Side: 2, Path: ".bak.0.foo", Kind: "file", Data: "1"}, {Side: 2, Path: "foo", Kind: "file", Data: "2"}}},
		{Name: "restart still excludes backups", Flags: local, Expect: Expect{Code: 0, Items: decisionCount(0)}, Checks: []FileCheck{{Side: 1, Path: ".bak.0.foo", Kind: "absent"}, {Side: 2, Path: ".bak.0.foo", Kind: "file", Data: "1"}}},
	}})
	for _, location := range []string{"local", "central"} {
		for _, limit := range []int{1, 3} {
			retention := append(append([]string{}, flags...), "-backuploc", location, "-maxbackups", fmt.Sprint(limit))
			s := Scenario{Name: fmt.Sprintf("backup-retention-%s-%d", location, limit)}
			for version := 0; version < 6; version++ {
				step := Step{Name: fmt.Sprintf("version-%d", version), Flags: retention, Ops: []FileOp{{Op: "write", Path: "f", Data: fmt.Sprintf("content-%d", version), Side: 1, Mtime: int64(1000 + version*2000)}}, Expect: Expect{Code: 0}}
				if version > 0 {
					side := 2
					if location == "central" {
						side = 3
						if remote {
							side = 5
						}
					}
					name := func(index int) string {
						if location == "central" && index == 0 {
							return "f"
						}
						return fmt.Sprintf(".bak.%d.f", index)
					}
					// Upstream rotates indices 0 through maxbackups inclusively.
					for index := 0; index <= limit && index < version; index++ {
						step.Checks = append(step.Checks, FileCheck{Side: side, Path: name(index), Kind: "file", Data: fmt.Sprintf("content-%d", version-1-index)})
					}
					step.Checks = append(step.Checks, FileCheck{Side: side, Path: name(limit + 1), Kind: "absent"})
				}
				s.Steps = append(s.Steps, step)
			}
			scenarios = append(scenarios, s)
		}
	}
	return scenarios
}
