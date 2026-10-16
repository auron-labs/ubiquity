package parity

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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
			Name: "initial push a->ssh-b",
			Ops:  []FileOp{{Op: "write", Path: "f", Data: "hello\n", Side: 1}},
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
func runOneSSH(t *testing.T, bin, ra, remoteURI, st, serverCmd string, flags []string) (string, int) {
	t.Helper()
	exp := make([]string, 0, len(flags)+4)
	for _, f := range flags {
		switch f {
		case "@A":
			exp = append(exp, ra)
		case "@B":
			exp = append(exp, remoteURI)
		default:
			exp = append(exp, f)
		}
	}
	exp = append(exp, "-servercmd", serverCmd, "-sshargs", "-o BatchMode=yes -o ConnectTimeout=5")
	args := append([]string{ra, remoteURI, "-batch", "-ui", "text", "-dumbtty"}, exp...)
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), "UNISON="+st, "UNISONLOCALHOSTNAME=parity")
	var sb strings.Builder
	cmd.Stdout = &sb
	cmd.Stderr = &sb
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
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

	base := t.TempDir()
	ra1 := filepath.Join(base, "ref", "a")
	rb1 := filepath.Join(base, "ref", "b")
	ra2 := filepath.Join(base, "go", "a")
	rb2 := filepath.Join(base, "go", "b")
	st1 := filepath.Join(base, "ref", "state")
	st2 := filepath.Join(base, "go", "state")
	for _, d := range []string{ra1, rb1, ra2, rb2, st1, st2} {
		os.MkdirAll(d, 0o755)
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

	for i, step := range s.Steps {
		applyOps(ra1, rb1, step.Ops)
		applyOps(ra2, rb2, step.Ops)
		outRef, codeRef := runOneSSH(t, ref, ra1, refURI, st1, ref, step.Flags)
		outGo, codeGo := runOneSSH(t, gob, ra2, goURI, st2, gob, step.Flags)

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
		if fmt.Sprint(sr) != fmt.Sprint(sg) || fmt.Sprint(sa1) != fmt.Sprint(sa2) {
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
