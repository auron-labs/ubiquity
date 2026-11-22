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

	"github.com/aaronflorey/unison-rs/internal/testcases"
)

// Behavioral adaptations of bcpierce00/unison v2.53.8 src/test.ml,
// commit 36bdb88f96477d121d5d7b49a93fc5e316b6534c (GPL-3.0-or-later).
// Each run restarts the executable, also checking archive persistence.
func upstreamScenarios(remote bool) []Scenario {
	return testcases.Upstream(remote)
}

func upstreamRPCScenarios() []Scenario {
	return testcases.RPC()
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
	return testcases.UnsafeFastcheck()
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
