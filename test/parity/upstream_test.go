// SPDX-License-Identifier: GPL-3.0-or-later
// Adapted test scenarios: Copyright 1999-2020 Benjamin C. Pierce.
// See LICENSE.upstream for the license of these adaptations.
package parity

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Behavioral adaptations of bcpierce00/unison v2.53.8 src/test.ml,
// commit 36bdb88f96477d121d5d7b49a93fc5e316b6534c (GPL-3.0-or-later).
// Each run restarts the executable, also checking archive persistence.
func upstreamScenarios(remote bool) []Scenario {
	var scenarios []Scenario
	for _, threads := range []string{"0", "1", "5", "6", "7"} {
		var ops []FileOp
		for _, item := range []struct {
			path, data string
			side       int
		}{
			{"a", "a", 1}, {"b", "b", 1}, {"d1/a", "a1", 1}, {"d1/b", "b1", 1},
			{"x", "x", 2}, {"y", "y", 2}, {"d2/x", "x2", 2}, {"d2/y", "y2", 2},
		} {
			ops = append(ops, FileOp{Op: "write", Path: item.path, Data: item.data, Side: item.side})
		}
		scenarios = append(scenarios, Scenario{Name: "propagation-threads-" + threads, Steps: []Step{
			{Name: "empty archives", Flags: []string{"-maxthreads", threads}, Expect: Expect{Code: 0, Items: decisionCount(0)}},
			{Name: "bidirectional tree union", Ops: ops, Flags: []string{"-maxthreads", threads}, Expect: Expect{Code: 0, Items: decisionCount(6)}, Checks: []FileCheck{
				{Side: 1, Path: "d2/y", Kind: "file", Data: "y2"}, {Side: 2, Path: "d1/b", Kind: "file", Data: "b1"},
			}},
		}})
	}
	scenarios = append(scenarios, Scenario{
		Name: "atomic-directories-conflict",
		Steps: []Step{{Name: "different atomic children", Flags: []string{"-atomic", "Name .git"}, Expect: Expect{Code: 1}, Ops: []FileOp{
			{Op: "write", Path: "foo/.git/a", Data: "foo"}, {Op: "write", Path: "foo/.git/b", Data: "bar"},
			{Op: "write", Path: "foo/.git/c", Data: "baz"},
			{Op: "write", Path: "foo/.git/d", Data: "quux", Side: 1}, {Op: "write", Path: "foo/.git/e", Data: "quux", Side: 2},
		}, Checks: []FileCheck{{Side: 1, Path: "foo/.git/e", Kind: "absent"}, {Side: 2, Path: "foo/.git/d", Kind: "absent"}}}},
	}, Scenario{
		Name: "atomic-directories-force-newer",
		Init: []FileOp{{Op: "write", Path: "foo/.git/a", Data: "foo", Mtime: 1000}, {Op: "write", Path: "foo/.git/b", Data: "bar", Mtime: 1000}, {Op: "write", Path: "foo/.git/c", Data: "baz", Mtime: 1000}, {Op: "touch", Path: "foo/.git", Mtime: 1000}},
		Steps: []Step{{Name: "sync", Expect: Expect{Code: 0}}, {Name: "select whole newer directory", Flags: []string{"-atomic", "Name .git", "-force", "newer"}, Expect: Expect{Code: 0}, Ops: []FileOp{
			{Op: "write", Path: "foo/.git/b", Data: "modified on R2", Side: 2, Mtime: 2000},
			{Op: "write", Path: "foo/.git/c", Data: "modified on R2", Side: 2, Mtime: 2000},
			{Op: "write", Path: "foo/.git/a", Data: "modified on R1", Side: 1, Mtime: 3000},
			{Op: "write", Path: "foo/.git/c", Data: "modified on R1", Side: 1, Mtime: 3000},
			{Op: "touch", Path: "foo/.git", Side: 2, Mtime: 2000},
			{Op: "touch", Path: "foo/.git", Side: 1, Mtime: 3000},
		}, Checks: []FileCheck{{Side: 2, Path: "foo/.git/b", Kind: "file", Data: "bar"}, {Side: 2, Path: "foo/.git/a", Kind: "file", Data: "modified on R1"}}}},
	})
	for _, tc := range []struct {
		name       string
		flags      []string
		backupSide int
		current    bool
	}{
		{"backups-1-central", []string{"-backup", "Name *"}, 3, false},
		{"backups-2-local", []string{"-backup", "Name *", "-backuploc", "local"}, 2, false},
		{"backups-3-current-local", []string{"-backup", "Name *", "-backupcurr", "Name *", "-backuploc", "local"}, 2, true},
		{"backups-4-current-central", []string{"-backup", "Name *", "-backupcurr", "Name *", "-maxbackups", "7"}, 3, true},
	} {
		if remote && tc.backupSide == 3 {
			tc.backupSide = 5
		}
		backupName := "x"
		if tc.backupSide == 2 {
			backupName = ".bak.0.x"
		}
		oldName := backupName
		if tc.current {
			oldName = ".bak.1.x"
		}
		create := Step{Name: "create", Flags: tc.flags, Ops: []FileOp{{Op: "write", Path: "x", Data: "foo", Side: 1, Mtime: 1000}}, Expect: Expect{Code: 0}}
		if tc.current {
			create.Checks = []FileCheck{{Side: tc.backupSide, Path: backupName, Kind: "file", Data: "foo"}}
		}
		scenarios = append(scenarios, Scenario{Name: tc.name, Steps: []Step{
			create,
			{Name: "overwrite and retain", Flags: tc.flags, Ops: []FileOp{{Op: "write", Path: "x", Data: "barr", Side: 1, Mtime: 2000}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: tc.backupSide, Path: oldName, Kind: "file", Data: "foo"}}},
			{Name: "overwrite from other root", Flags: tc.flags, Ops: []FileOp{{Op: "write", Path: "x", Data: "bazzz", Side: 2, Mtime: 3000}}, Expect: Expect{Code: 0}},
		}})
	}
	scenarios = append(scenarios, Scenario{Name: "backups-6-prefix-suffix", Steps: []Step{{
		Name: "current backup in subdirectory", Flags: []string{"-backup", "Name *", "-backupcurr", "Name *", "-backuploc", "local", "-backupprefix", "back/$VERSION-", "-backupsuffix", ".backup"},
		Ops: []FileOp{{Op: "write", Path: "x", Data: "foo", Side: 1}}, Expect: Expect{Code: 0},
		Checks: []FileCheck{{Side: 1, Path: "back/0-x.backup", Kind: "file", Data: "foo"}, {Side: 2, Path: "back/0-x.backup", Kind: "file", Data: "foo"}},
	}}}, Scenario{Name: "links-2-dangling-follow", Steps: []Step{{
		Name: "reject dangling target", Flags: []string{"-follow", "Name y"}, Ops: []FileOp{{Op: "symlink", Path: "y", Data: "x", Side: 1}},
		Expect: Expect{Code: -1}, Checks: []FileCheck{{Side: 2, Path: "y", Kind: "absent"}},
	}}})
	for _, links := range []bool{false, true} {
		name, op, oldTarget, newTarget := "backups-5-directories", "write", "./foo", "./barr"
		if links {
			name, op = "links-1-directories-and-links", "symlink"
		}
		side, version, oldChild, oldData := 3, "2", "a", "foo"
		if remote {
			side, version = 5, "1"
			oldChild, oldData = "b", "barr"
		}
		flags := []string{"-backup", "Name *", "-backupcurr", "Name *", "-maxbackups", "7"}
		scenarios = append(scenarios, Scenario{Name: name, Steps: []Step{
			{Name: "create tree", Flags: flags, Ops: []FileOp{{Op: "write", Path: "x/a", Data: "foo", Side: 1}, {Op: op, Path: "x/l", Data: oldTarget, Side: 1}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: side, Path: "x/a", Kind: "file", Data: "foo"}}},
			{Name: "edit add and delete in tree", Flags: flags, Ops: []FileOp{{Op: "rm", Path: "x/a", Side: 2}, {Op: "write", Path: "x/b", Data: "barr", Side: 2}, {Op: "rm", Path: "x/l", Side: 2}, {Op: op, Path: "x/l", Data: newTarget, Side: 2}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 3, Path: "x/a", Kind: "file", Data: "foo"}, {Side: 3, Path: "x/b", Kind: "file", Data: "barr"}}},
			{Name: "replace directory with file", Flags: flags, Ops: []FileOp{{Op: "rm", Path: "x", Side: 1}, {Op: "write", Path: "x", Data: "bazzz", Side: 1}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: side, Path: "x", Kind: "file", Data: "bazzz"}, {Side: side, Path: ".bak." + version + ".x/" + oldChild, Kind: "file", Data: oldData}}},
		}})
	}
	return scenarios
}

func upstreamRPCScenarios() []Scenario {
	return []Scenario{
		{Name: "rpc-transfer-append", Steps: []Step{{
			Name: "pull large remote file", Ops: []FileOp{{Op: "write", Path: "bigfile", Data: strings.Repeat(".", 1024*1024+32), Side: 2}}, Expect: Expect{Code: 0},
		}}},
		{Name: "rpc-update-props", Init: []FileOp{{Op: "write", Path: "a", Data: "x", Side: 2, Mtime: 1000}}, Steps: []Step{
			{Name: "pull", Flags: []string{"-times"}, Expect: Expect{Code: 0}, SnapMtime: []string{"a"}},
			{Name: "remote timestamp-only update", Flags: []string{"-times"}, Ops: []FileOp{{Op: "touch", Path: "a", Side: 2, Mtime: 3000}}, Expect: Expect{Code: 0}, SnapMtime: []string{"a"}},
		}},
		{Name: "rpc-replace-archive", Steps: []Step{
			{Name: "push", Ops: []FileOp{{Op: "write", Path: "n", Data: "to delete", Side: 1}}, Expect: Expect{Code: 0}},
			{Name: "remote delete", Flags: []string{"-confirmbigdel=false"}, Ops: []FileOp{{Op: "rm", Path: "n", Side: 2}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 1, Path: "n", Kind: "absent"}}},
		}},
		{Name: "rpc-mkdir-setdirprop", Steps: []Step{{
			Name: "push empty directory", Ops: []FileOp{{Op: "mkdir", Path: "subd", Side: 1}, {Op: "chmod", Path: "subd", Mode: 0o700, Side: 1}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "subd", Kind: "directory"}},
		}}},
		{Name: "rpc-merge", Steps: []Step{{
			Name: "merge conflicting creations", Flags: []string{"-merge", "Name ma -> echo x > NEW", "-backupcurr", "Name ma"},
			Ops: []FileOp{{Op: "write", Path: "ma", Data: "a", Side: 1}, {Op: "write", Path: "ma", Data: "b", Side: 2}}, Expect: Expect{Code: 0},
			Checks: []FileCheck{{Side: 1, Path: "ma", Kind: "file", Data: "x\n"}, {Side: 2, Path: "ma", Kind: "file", Data: "x\n"}},
		}}},
	}
}

func TestUpstreamScenarios(t *testing.T) {
	for _, scenario := range append(upstreamScenarios(false), upstreamBackupScenarios(false)...) {
		t.Run(scenario.Name, func(t *testing.T) { Run(t, scenario) })
	}
}

func TestUpstreamUnsafeFastcheck(t *testing.T) {
	Run(t, upstreamUnsafeFastcheckScenario())
}

func TestUpstreamSSHUnsafeFastcheck(t *testing.T) {
	RunSSH(t, upstreamUnsafeFastcheckScenario())
}

func upstreamUnsafeFastcheckScenario() Scenario {
	return Scenario{Name: "fastercheckUNSAFE-1", Steps: []Step{
		{Name: "same-size conflicting creations", Flags: []string{"-fastercheckUNSAFE"}, Ops: []FileOp{{Op: "write", Path: "x", Data: "foo", Side: 1}, {Op: "write", Path: "x", Data: "bar", Side: 2}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 1, Path: "x", Kind: "file", Data: "foo"}, {Side: 2, Path: "x", Kind: "file", Data: "bar"}}},
		{Name: "length-changing edit", Flags: []string{"-fastercheckUNSAFE"}, Ops: []FileOp{{Op: "write", Path: "x", Data: "newcontents", Side: 1}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "x", Kind: "file", Data: "newcontents"}}},
		{Name: "reset both replicas", Flags: []string{"-fastercheckUNSAFE"}, Ops: []FileOp{{Op: "rm", Path: "x"}}, Expect: Expect{Code: 0, Items: decisionCount(0)}},
		{Name: "same-size initial versions again", Flags: []string{"-fastercheckUNSAFE"}, Ops: []FileOp{{Op: "write", Path: "x", Data: "foo", Side: 1, Mtime: 1000}, {Op: "write", Path: "x", Data: "bar", Side: 2, Mtime: 1000}}, Expect: Expect{Code: 0, Items: decisionCount(0)}},
		{Name: "same-size edit must propagate", Flags: []string{"-fastercheckUNSAFE"}, Ops: []FileOp{{Op: "write", Path: "x", Data: "f00", Side: 1, Mtime: 3000}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 1, Path: "x", Kind: "file", Data: "f00"}, {Side: 2, Path: "x", Kind: "file", Data: "f00"}}},
		{Name: "reset for unilateral creation", Flags: []string{"-fastercheckUNSAFE"}, Ops: []FileOp{{Op: "rm", Path: "x"}}, Expect: Expect{Code: 0, Items: decisionCount(0)}},
		{Name: "creation still propagates", Flags: []string{"-fastercheckUNSAFE"}, Ops: []FileOp{{Op: "write", Path: "x", Data: "foo", Side: 1}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "x", Kind: "file", Data: "foo"}}},
	}}
}

func TestUpstreamSSHScenarios(t *testing.T) {
	for _, scenario := range append(append(upstreamScenarios(true), upstreamBackupScenarios(true)...), upstreamRPCScenarios()...) {
		t.Run(scenario.Name, func(t *testing.T) { RunSSH(t, scenario) })
	}
}

// Run the real upstream suite as a reference-health check. Never pass -selftest
// arbitrary user paths: upstream deletes its roots and backup directory.
func TestReferenceSelftest(t *testing.T) {
	base := t.TempDir()
	state := filepath.Join(base, "test-state")
	must(t, os.MkdirAll(state, 0o700))
	poison := filepath.Join(base, "test-do-not-touch")
	must(t, os.MkdirAll(poison, 0o700))
	must(t, os.WriteFile(filepath.Join(poison, "sentinel"), []byte("preserved"), 0o600))
	t.Setenv("UNISONBACKUPDIR", poison)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, refBin(t), "-ui", "text", "-selftest",
		filepath.Join(base, "test-a"), filepath.Join(base, "test-b"), "-backupdir", filepath.Join(base, "test-backup"))
	cmd.Dir = base
	cmd.Env = runEnvironment(state, cmd.Args[1:])
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Success :-)") {
		t.Fatalf("upstream selftest: %v\n%s", err, out)
	}
	checkFiles(t, []FileCheck{{Side: 4, Path: "test-do-not-touch/sentinel", Kind: "file", Data: "preserved"}}, "", "", base)
	t.Logf("upstream internal suite completed: %s", strings.TrimSpace(string(out)))
}

func TestReferenceSSHSelftest(t *testing.T) {
	if !sshAvail() {
		t.Skip("ssh -o BatchMode=yes localhost unavailable")
	}
	base := t.TempDir()
	state := filepath.Join(base, "test-state")
	must(t, os.MkdirAll(state, 0o700))
	bin := refBin(t)
	out, code := runOneSSH(t, bin, filepath.Join(base, "test-a"), "ssh://localhost//"+filepath.Join(base, "test-b"), state, bin, []string{"-selftest", "-killserver"})
	if code != 0 || !strings.Contains(out, "Success :-)") {
		t.Fatalf("upstream remote selftest exit=%d\n%s", code, out)
	}
	t.Log(out)
}
