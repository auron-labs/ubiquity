// SPDX-License-Identifier: GPL-3.0-or-later
// Adapted from Unison src/test.ml, Copyright 1999-2020 Benjamin C. Pierce.
// See LICENSE.upstream.
package parity

import (
	"testing"

	"github.com/aaronflorey/unison-rs/internal/testcases"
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
	return testcases.Backups(remote)
}
