package parity

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

// SSH parity scenarios: root B is remote (ssh://localhost<abs path>).
// Both binaries spawn their own `-server` over the system ssh; the
// reference speaks its native protocol with itself, the port speaks
// the JSON wire protocol with itself. What is compared is identical
// end-to-end BEHAVIOR (decisions + resulting trees), not wire format.
//
// Root syntax note: upstream treats ssh://host/path as home-relative;
// ssh://host//path is absolute. This port treats ssh://host/path as
// absolute directly (and also accepts the // form). The harness
// translates accordingly.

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

// sshAvail reports whether loopback ssh works in batch mode.
func sshAvail() bool {
	cmd := exec.Command("ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", "localhost", "true")
	return cmd.Run() == nil
}

// runOneSSH runs bin with root A local and root B given as an ssh://
// URI naming remotePath on localhost. serverCmd is the binary's own
// path (each binary appends its server flag itself).
func runOneSSH(t *testing.T, bin, ra, remoteURI, st, serverCmd string, flags []string, input ...string) (string, int) {
	t.Helper()
	// Loopback servers need their own state and backup paths; SSH does not
	// forward the client's UNISON environment by default.
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	remoteState := filepath.Join(st, "remote-state")
	must(t, os.MkdirAll(remoteState, 0o700))
	wrapper := filepath.Join(st, "remote-server")
	backupEnv := "export UNISONBACKUPDIR=" + quote(filepath.Join(st, "remote-backup"))
	if hasBackupDir(flags) {
		backupEnv = "unset UNISONBACKUPDIR"
	}
	must(t, os.WriteFile(wrapper, []byte("#!/bin/sh\nexport UNISON="+quote(remoteState)+"\n"+backupEnv+"\nprintf '%s\\n' \"$0\" > \"$UNISON/server-command\"\nexec "+quote(serverCmd)+" \"$@\"\n"), 0o700))
	sshClient := filepath.Join(st, "ssh-client")
	for _, flag := range flags {
		if flag == "@SSH" {
			must(t, os.WriteFile(sshClient, []byte("#!/bin/sh\nprintf started > \"$0.started\"\nprintf '%s\\n' \"$@\" > \"$0.args\"\nexec ssh \"$@\"\n"), 0o700))
			break
		}
	}
	for _, flag := range flags {
		if flag == "-addversionno" || flag == "-addversionno=true" {
			version, err := exec.Command(bin, "-version").Output()
			must(t, err)
			match := regexp.MustCompile(`version ([0-9]+\.[0-9]+)`).FindSubmatch(version)
			if match == nil {
				t.Fatalf("cannot parse server version: %s", version)
			}
			if err := os.Symlink(wrapper, wrapper+"-"+string(match[1])); err != nil && !os.IsExist(err) {
				t.Fatal(err)
			}
			break
		}
	}
	exp := []string{"-servercmd", wrapper, "-sshargs", "-o BatchMode=yes -o ConnectTimeout=5"}
	for _, f := range flags {
		exp = append(exp, strings.NewReplacer("@A", ra, "@B", remoteURI, "@STATE", st, "@BACKUP", filepath.Join(st, "backup"), "@SERVER", wrapper, "@SSH", sshClient).Replace(f))
	}
	args := append([]string{ra, remoteURI, "-batch", "-ui", "text", "-dumbtty"}, exp...)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	if len(input) > 0 {
		cmd.Stdin = strings.NewReader(input[0])
	}
	cmd.Dir = st
	cmd.WaitDelay = time.Second
	cmd.Env = runEnvironment(st, flags)
	var sb strings.Builder
	cmd.Stdout = &sb
	cmd.Stderr = &sb
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("run %s timed out: %v\n%s", bin, ctx.Err(), sb.String())
	}
	code := 0
	ee := &exec.ExitError{}
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("run %s: %v", bin, err)
	}
	return sb.String(), code
}

// RunSSH executes a scenario with root B over ssh://localhost for both
// binaries and compares exit codes, decisions and resulting trees.
func RunSSH(t *testing.T, s Scenario) {
	t.Helper()
	if !sshAvail() {
		t.Skip("ssh -o BatchMode=yes localhost unavailable")
	}
	ref := refBin(t)
	gob := goBin(t)

	base := replicaTempDir(t)
	ra1 := filepath.Join(base, "ref", "a")
	rb1 := filepath.Join(base, "ref", "b")
	ra2 := filepath.Join(base, "go", "a")
	rb2 := filepath.Join(base, "go", "b")
	st1 := filepath.Join(base, "ref", "state")
	st2 := filepath.Join(base, "go", "state")
	for _, d := range []string{ra1, rb1, ra2, rb2, st1, st2} {
		must(t, os.MkdirAll(d, 0o755))
	}
	// ssh://host//abs is upstream's absolute form; ssh://host/abs is
	// this port's absolute form. Both address rb on localhost.
	refURI := "ssh://localhost//" + rb1
	goURI := "ssh://localhost" + rb2

	applyOps := func(ra, rb string, ops []FileOp) {
		for _, op := range ops {
			switch op.Side {
			case 1:
				applyOp(t, ra, op)
			case 2:
				applyOp(t, rb, op)
			default:
				applyOp(t, ra, op)
				applyOp(t, rb, op)
			}
		}
	}
	applyOps(ra1, rb1, s.Init)
	applyOps(ra2, rb2, s.Init)
	prepareProfiles(t, s.Profiles, ra1, refURI, st1)
	prepareProfiles(t, s.Profiles, ra2, goURI, st2)

	for i, step := range s.Steps {
		refAudit := captureMoveAudit(t, step.Expect.Moves, st1, true)
		goAudit := captureMoveAudit(t, step.Expect.Moves, st2, false)
		movesRef := captureMoves(t, step.Moves, ra1, rb1)
		movesGo := captureMoves(t, step.Moves, ra2, rb2)
		applyOps(ra1, rb1, step.Ops)
		applyOps(ra2, rb2, step.Ops)
		beforeRef := [2]map[string]string{snapshot(t, ra1, nil), snapshot(t, rb1, nil)}
		beforeGo := [2]map[string]string{snapshot(t, ra2, nil), snapshot(t, rb2, nil)}
		outRef, codeRef := runOneSSH(t, ref, ra1, refURI, st1, ref, step.Flags, step.Input)
		outGo, codeGo := runOneSSH(t, gob, ra2, goURI, st2, gob, step.Flags, step.Input)

		checkSyncInvariants(t, step.Invariants, beforeRef, ra1, rb1, st1, codeRef, func() (string, int) { return runOneSSH(t, ref, ra1, refURI, st1, ref, step.Flags, step.Input) })
		checkSyncInvariants(t, step.Invariants, beforeGo, ra2, rb2, st2, codeGo, func() (string, int) { return runOneSSH(t, gob, ra2, goURI, st2, gob, step.Flags, step.Input) })
		checkOutput(t, step.OutputChecks, outRef, "ref")
		checkOutput(t, step.OutputChecks, outGo, "go")
		refAudit()
		goAudit()
		movesRef()
		movesGo()
		compareXattrs(t, step.SnapXattrs, ra1, rb1, ra2, rb2)
		compareOwnership(t, step.SnapOwnership, ra1, rb1, ra2, rb2)
		checkFiles(t, step.Checks, ra1, rb1, st1)
		checkFiles(t, step.Checks, ra2, rb2, st2)
		compareBackups(t, st1, st2, "backup")
		compareBackups(t, st1, st2, "remote-backup")

		if step.Expect.Code >= 0 {
			if codeRef != step.Expect.Code {
				t.Errorf("step %d %s: ref exit=%d want=%d\n%s", i, step.Name, codeRef, step.Expect.Code, outRef)
			}
			if codeGo != step.Expect.Code {
				t.Errorf("step %d %s: go exit=%d want=%d\n%s", i, step.Name, codeGo, step.Expect.Code, outGo)
			}
		}
		if codeRef != codeGo {
			t.Errorf("step %d %s: exit mismatch ref=%d go=%d\nref:\n%s\ngo:\n%s",
				i, step.Name, codeRef, codeGo, outRef, outGo)
		}
		dr, dg := decisions(outRef), decisions(outGo)
		if step.CompareOrder {
			dr, dg = decisionLines(outRef), decisionLines(outGo)
		}
		checkDecisionCount(t, step.Expect.Items, dr, dg)
		if strings.Join(dr, "|") != strings.Join(dg, "|") {
			t.Errorf("step %d %s: decisions differ\nref: %v\ngo:  %v\n-- ref out --\n%s\n-- go out --\n%s",
				i, step.Name, dr, dg, outRef, outGo)
		}
		mset := map[string]bool{}
		for _, p := range step.SnapMtime {
			mset[p] = true
		}
		sr, sg := snapshot(t, rb1, mset), snapshot(t, rb2, mset)
		sa1, sa2 := snapshot(t, ra1, mset), snapshot(t, ra2, mset)
		checkReferenceTransferTemp(t, sr, step.ReferenceTransferTemp)
		// Remote staging survives a completed data transfer when properties
		// fail, so a later process can reuse verified bytes (C-XFER-1.2).
		checkTransferTemp(t, sg, step.ReferenceTransferTemp, `[0-9a-f]{1,16}\.[0-9a-f]{1,16}`, "644", "port remote")
		if !reflect.DeepEqual(sr, sg) || !reflect.DeepEqual(sa1, sa2) {
			t.Errorf("step %d %s: trees differ\nref a=%v b=%v\ngo a=%v b=%v",
				i, step.Name, sa1, sr, sa2, sg)
		}
	}
}

func TestSSHCorpus(t *testing.T) {
	for _, s := range sshCorpus {
		t.Run(s.Name, func(t *testing.T) { RunSSH(t, s) })
	}
}
