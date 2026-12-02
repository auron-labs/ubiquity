// SPDX-License-Identifier: GPL-3.0-or-later
// Adapted test scenarios: Copyright 1999-2020 Benjamin C. Pierce.
// See LICENSE.upstream for the license of these adaptations.
package parity

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aaronflorey/unison-rs/internal/selftest"
)

// Behavioral adaptations of bcpierce00/unison v2.53.8 src/test.ml,
// commit 36bdb88f96477d121d5d7b49a93fc5e316b6534c (GPL-3.0-or-later).
// Each run restarts the executable, also checking archive persistence.
func TestUpstreamScenarios(t *testing.T) {
	for _, scenario := range append(selftest.Upstream(false), selftest.Backups(false)...) {
		t.Run(scenario.Name, func(t *testing.T) { localLane.run(t, scenario) })
	}
}

func TestUpstreamUnsafeFastcheck(t *testing.T) {
	localLane.run(t, selftest.UnsafeFastcheck())
}

func TestUpstreamSSHUnsafeFastcheck(t *testing.T) {
	sshLane.run(t, selftest.UnsafeFastcheck())
}

func TestUpstreamSSHScenarios(t *testing.T) {
	for _, scenario := range append(append(selftest.Upstream(true), selftest.Backups(true)...), selftest.RPC()...) {
		t.Run(scenario.Name, func(t *testing.T) { sshLane.run(t, scenario) })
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
	cmd := exec.Command(refBin(t), "-ui", "text", "-selftest",
		filepath.Join(base, "test-a"), filepath.Join(base, "test-b"), "-backupdir", filepath.Join(base, "test-backup"))
	cmd.Dir = base
	cmd.Env = runEnvironment(state, cmd.Args[1:])
	var out strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &out
	if code := runCommand(t, cmd, 3*time.Minute); code != 0 || !strings.Contains(out.String(), "Success :-)") {
		t.Fatalf("upstream selftest exit=%d\n%s", code, &out)
	}
	checkFiles(t, []FileCheck{{Side: 4, Path: "test-do-not-touch/sentinel", Kind: "file", Data: "preserved"}}, "", "", base)
	t.Logf("upstream internal suite completed: %s", strings.TrimSpace(out.String()))
}

func TestReferenceSSHSelftest(t *testing.T) {
	base := t.TempDir()
	state := filepath.Join(base, "test-state")
	must(t, os.MkdirAll(state, 0o700))
	ref := engine{name: "reference", bin: refBin(t)}
	out, code := runOneSSH(t, ref.bin, filepath.Join(base, "test-a"), ref.sshURI("localhost", filepath.Join(base, "test-b")), state, ref.bin, []string{"-selftest", "-killserver"})
	if code != 0 || !strings.Contains(out, "Success :-)") {
		t.Fatalf("upstream remote selftest exit=%d\n%s", code, out)
	}
	t.Log(out)
}
