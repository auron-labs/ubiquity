// Package parity runs each scenario against the reference Unison binary and
// this port, then compares exit codes, reconcile decisions (normalized listing
// lines) and the resulting file trees (contents, modes, symlink targets and
// directory structure). A missing reference binary or fixture fails the test.
// Checks that need loopback SSH skip when it is unavailable; scripts/parity.py
// reports any skip as an incomplete run.
package parity

import (
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aaronflorey/unison-rs/internal/selftest"

	"golang.org/x/sys/unix"
)

type FileOp = selftest.FileOp

type Expect = selftest.Expect

type Step = selftest.Step

type OutputCheck = selftest.OutputCheck

type MoveCheck = selftest.MoveCheck

// FileCheck supplies an independent expected result, in addition to differential comparison.
type FileCheck = selftest.FileCheck

type Scenario = selftest.Scenario

// Profiles express equivalent native configuration files for the two engines.
type ProfileFixture = selftest.ProfileFixture

// engine is one implementation under comparison; ext is its native profile extension.
type engine struct {
	name, bin, ext string
}

func engines(t *testing.T) []engine {
	return []engine{{"reference", refBin(t), "prf"}, {"port", goBin(t), "pkl"}}
}

// sshURI addresses the absolute path p on host. Upstream reads ssh://host/path
// as relative to the remote home and needs ssh://host//path; the port reads
// ssh://host/path as absolute.
func (e engine) sshURI(host, p string) string {
	if e.name == "reference" {
		return "ssh://" + host + "/" + p
	}
	return "ssh://" + host + p
}

// lane says where replica b lives: a local directory, or the same directory
// reached through each engine's own server over loopback SSH.
type lane struct {
	name   string
	remote bool
}

var (
	localLane = lane{"local", false}
	sshLane   = lane{"ssh", true}
	lanes     = []lane{localLane, sshLane}
)

func (l lane) root(e engine, b string) string {
	if l.remote {
		return e.sshURI("localhost", b)
	}
	return b
}

// runOne runs e once with replica a local and replica b reached over l.
func (l lane) runOne(t *testing.T, e engine, a, b, st string, flags []string, input ...string) (string, int) {
	t.Helper()
	if l.remote {
		return runOneSSH(t, e.bin, a, l.root(e, b), st, e.bin, flags, input...)
	}
	return runOne(t, e.bin, a, b, st, flags, input...)
}

var sshAvailable = sync.OnceValue(func() bool {
	return exec.Command("ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", "localhost", "true").Run() == nil
})

func requireSSH(t *testing.T) {
	t.Helper()
	if !sshAvailable() {
		t.Skip("loopback SSH unavailable (ssh -o BatchMode=yes localhost true failed)")
	}
}

func checkTransferTemp(t *testing.T, tree map[string]string, check *FileCheck, suffix, mode, engine string) {
	t.Helper()
	if check == nil {
		return
	}
	pattern := regexp.MustCompile(`^\.unison\.` + regexp.QuoteMeta(check.Path) + `\.` + suffix + `\.unison\.tmp$`)
	count := 0
	for path, value := range tree {
		if pattern.MatchString(path) {
			count++
			if want := "F|" + mode + "|" + check.Data; value != want {
				t.Errorf("%s transfer temp %s = %q, want %q", engine, path, value, want)
			}
			delete(tree, path)
		}
	}
	if count != 1 {
		t.Errorf("%s retained transfer temps = %d, want 1", engine, count)
	}
}

func checkOutput(t *testing.T, checks []OutputCheck, output, engine string) {
	t.Helper()
	for _, check := range checks {
		pattern, err := regexp.Compile(check.Pattern)
		must(t, err)
		if pattern.MatchString(ansiRe.ReplaceAllString(output, "")) == check.Absent {
			t.Errorf("%s output pattern %q: expected absent=%v\n%s", engine, check.Pattern, check.Absent, output)
		}
	}
}

// repoRoot is found from this source file, so a compiled test binary run from
// another directory still finds the schema and the command sources.
func repoRoot(t *testing.T) string {
	t.Helper()
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate repository root")
	}
	return filepath.Join(filepath.Dir(source), "..", "..")
}

func prepareProfiles(t *testing.T, fixture *ProfileFixture, ra, rb, state string) {
	t.Helper()
	if fixture == nil {
		return
	}
	schema := filepath.Join(repoRoot(t), "pkl", "Unison.pkl")
	expand := strings.NewReplacer("@A", ra, "@B", rb)
	must(t, os.WriteFile(filepath.Join(state, "default.prf"), []byte(expand.Replace(fixture.Reference)), 0o600))
	must(t, os.WriteFile(filepath.Join(state, "default.pkl"), []byte("amends "+strconv.Quote(filepath.Clean(schema))+"\n"+expand.Replace(fixture.Port)), 0o600))
}

func refBin(t *testing.T) string {
	t.Helper()
	if v := os.Getenv("UNISON_REF_BIN"); v != "" {
		return v
	}
	p := filepath.Join(repoRoot(t), ".ref", "unison-src", "src", "unison")
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("reference binary missing at %s (build .ref/unison-src first)", p)
	}
	return p
}

func goBin(t *testing.T) string {
	t.Helper()
	if v := os.Getenv("UNISON_GO_BIN"); v != "" {
		return v
	}
	p := filepath.Join(os.TempDir(), "unison-parity-go")
	// Always rebuild (go build cache makes this near-free): a stale
	// binary must never silently pass.
	cmd := exec.Command("go", "build", "-o", p, "./cmd/unison")
	cmd.Dir = repoRoot(t)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build go binary: %v\n%s", err, out)
	}
	return p
}

func applyOp(t *testing.T, root string, op FileOp) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(op.Path))
	switch op.Op {
	case "write":
		must(t, os.MkdirAll(filepath.Dir(p), 0o755))
		if err := os.WriteFile(p, []byte(op.Data), 0o644); err != nil {
			t.Fatal(err)
		}
	case "append":
		must(t, os.MkdirAll(filepath.Dir(p), 0o755))
		f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.WriteString(op.Data)
		closeErr := f.Close()
		must(t, err)
		must(t, closeErr)
	case "mkdir":
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	case "symlink":
		must(t, os.MkdirAll(filepath.Dir(p), 0o755))
		if err := os.Symlink(op.Data, p); err != nil {
			t.Fatal(err)
		}
	case "rm":
		must(t, os.RemoveAll(p))
	case "rename":
		dst := filepath.Join(root, filepath.FromSlash(op.Data))
		must(t, os.MkdirAll(filepath.Dir(dst), 0o755))
		must(t, os.Rename(p, dst))
	case "xattr":
		must(t, unix.Setxattr(p, op.Attr, []byte(op.Data), 0))
	case "rmxattr":
		must(t, unix.Removexattr(p, op.Attr))
	case "acl":
		if out, err := exec.Command("setfacl", "-m", op.Data, p).CombinedOutput(); err != nil {
			t.Fatalf("setfacl: %v\n%s", err, out)
		}
	case "chmod":
		if err := os.Chmod(p, os.FileMode(op.Mode)); err != nil {
			t.Fatal(err)
		}
	case "chgrp":
		groups, err := os.Getgroups()
		must(t, err)
		gid := -1
		for _, group := range groups {
			if group != os.Getgid() {
				gid = group
				break
			}
		}
		if gid < 0 {
			t.Fatal("group fixture needs a supplementary group (the Docker runner supplies nogroup)")
		}
		must(t, os.Chown(p, -1, gid))
	case "touch":
		now := time.Unix(op.Mtime, op.Nsec)
		must(t, os.Chtimes(p, now, now))
	default:
		t.Fatalf("unknown fixture operation %q", op.Op)
	}
	if op.Mtime != 0 || op.Nsec != 0 {
		must(t, os.Chtimes(p, time.Unix(op.Mtime, op.Nsec), time.Unix(op.Mtime, op.Nsec)))
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func snapshotMode(mode os.FileMode) os.FileMode {
	return mode & (os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky)
}

// snapshot records the resulting tree: rel path -> type|mode|content,
// with an extra |<mtime-unix-nano> field for paths in mtimes (nil = none).
func snapshot(t *testing.T, root string, mtimes map[string]bool) map[string]string {
	t.Helper()
	res := map[string]string{}
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		mt := ""
		if mtimes[rel] {
			mt = fmt.Sprintf("|%d", info.ModTime().UnixNano())
		}
		if info.Mode()&os.ModeSymlink != 0 {
			tgt, err := os.Readlink(p)
			if err != nil {
				return err
			}
			res[rel] = fmt.Sprintf("L|%o%s|%s", snapshotMode(info.Mode()), mt, tgt)
			return nil
		}
		if info.IsDir() {
			res[rel] = fmt.Sprintf("D|%o%s|", snapshotMode(info.Mode()), mt)
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		res[rel] = fmt.Sprintf("F|%o%s|%s", snapshotMode(info.Mode()), mt, string(b))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// decisionRe extracts the per-path decision from reconcile output.
// Reference prints "<left-status> <arrow> <right-status>    <path>";
// this port prints "<left-status> <arrow> <path>". Arrow inventory
// (uitext.ml:411-416): ----> ====> --?-> ==?=> (L→R), <---- <====
// <-?-- <=?== (R→L — note: no trailing >), <-?-> <=?=> (conflict),
// <-M-> <=M=> (merge). Statuses may be multi-word on either side
// ("new file", "unchanged file"), so the left side is a lazy token
// run (or empty when that replica is unchanged — the column is left
// blank). The right status is a fixed-width column, separated from
// the path by at least two spaces in both text UIs.
// scripts/common.py keeps a copy; testdata/normalization.json holds both to the same results.
var (
	decisionRe = regexp.MustCompile(`^[ \t]*(?:\S+[ \t]+)*?(<[-=M?]+>?|[-=M?]+>)[ \t]+?(?:\S+(?: \S+)*?)?[ \t]{2,}(.+?)\s*$`)
	ansiRe     = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]")
)

func decisionLines(out string) []string {
	var res []string
	for ln := range strings.SplitSeq(ansiRe.ReplaceAllString(out, ""), "\n") {
		// Connection banners and bracket-prefixed trace/log records are not
		// UI rows. Copy diagnostics contain arrows and padded file properties.
		trimmed := strings.TrimSpace(ln)
		if strings.HasPrefix(trimmed, "Connected") || strings.HasPrefix(trimmed, "[") {
			continue
		}
		m := decisionRe.FindStringSubmatch(ln)
		if m == nil {
			continue
		}
		arrow := strings.ReplaceAll(m[1], "=", "-")
		tail := strings.TrimSpace(m[2])
		res = append(res, arrow+" "+tail)
	}
	return res
}

func decisions(out string) []string {
	res := decisionLines(out)
	sort.Strings(res)
	return res
}

func hasBackupDir(flags []string) bool {
	for _, flag := range flags {
		if flag == "-backupdir" || strings.HasPrefix(flag, "-backupdir=") {
			return true
		}
	}
	return false
}

func runEnvironment(state string, flags []string) []string {
	var env []string
	for _, value := range os.Environ() {
		if !strings.HasPrefix(value, "UNISONBACKUPDIR=") {
			env = append(env, value)
		}
	}
	// Upstream gives the environment priority over backupdir; leave it unset
	// when exercising an explicit directory, and isolate the default otherwise.
	if !hasBackupDir(flags) {
		env = append(env, "UNISONBACKUPDIR="+filepath.Join(state, "backup"))
	}
	return append(env, "UNISON="+state, "UNISONLOCALHOSTNAME=parity")
}

// runOne runs bin on local roots ra and rb. Flag tokens @A, @B, @STATE and
// @BACKUP expand to those roots, the state directory and its backup directory.
func runOne(t *testing.T, bin, ra, rb, st string, flags []string, input ...string) (string, int) {
	t.Helper()
	exp := make([]string, len(flags))
	for i, f := range flags {
		exp[i] = strings.NewReplacer("@A", ra, "@B", rb, "@STATE", st, "@BACKUP", filepath.Join(st, "backup")).Replace(f)
	}
	args := append([]string{ra, rb, "-batch", "-ui", "text", "-dumbtty"}, exp...)
	if slices.Contains(flags, "-root") {
		args = append([]string{"-batch", "-ui", "text", "-dumbtty"}, exp...)
	}
	return runCLI(t, bin, st, args, input...)
}

// runOneSSH runs bin with root A local and root B the ssh:// URI remoteURI.
// serverCmd is the server executable; a wrapper in st/remote-server gives it
// its own state and backup directories. Besides runOne's placeholders, @SERVER
// expands to that wrapper and @SSH to a recording ssh client in st/ssh-client.
func runOneSSH(t *testing.T, bin, ra, remoteURI, st, serverCmd string, flags []string, input ...string) (string, int) {
	t.Helper()
	requireSSH(t)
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
	if slices.Contains(flags, "@SSH") {
		must(t, os.WriteFile(sshClient, []byte("#!/bin/sh\nprintf started > \"$0.started\"\nprintf '%s\\n' \"$@\" > \"$0.args\"\nexec ssh \"$@\"\n"), 0o700))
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
	return runCLI(t, bin, st, append([]string{ra, remoteURI, "-batch", "-ui", "text", "-dumbtty"}, exp...), input...)
}

// runCLI runs bin with args in state directory st and returns its combined
// output and exit code.
func runCLI(t *testing.T, bin, st string, args []string, input ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	if len(input) > 0 {
		cmd.Stdin = strings.NewReader(input[0])
	}
	cmd.Dir = st
	cmd.Env = runEnvironment(st, args)
	var sb strings.Builder
	cmd.Stdout = &sb
	cmd.Stderr = &sb
	code := runCommand(t, cmd, 30*time.Second)
	return sb.String(), code
}

// runCommand runs cmd and returns its exit code. Exceeding timeout or failing
// to start fails the test.
func runCommand(t *testing.T, cmd *exec.Cmd, timeout time.Duration) int {
	t.Helper()
	cmd.WaitDelay = time.Second
	must(t, cmd.Start())
	timer := time.AfterFunc(timeout, func() { _ = cmd.Process.Kill() })
	err := cmd.Wait()
	if !timer.Stop() {
		t.Fatalf("%s timed out after %v\n%v", cmd, timeout, cmd.Stdout)
	}
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		return exit.ExitCode()
	}
	must(t, err)
	return 0
}

// replicaTempDir unlocks read-only fixture directories after all assertions,
// before testing.TempDir removes the disposable replicas. It never follows links.
func replicaTempDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Cleanup(func() {
		err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				return err
			}
			if entry.IsDir() {
				info, err := entry.Info()
				if err != nil {
					return err
				}
				if info.Mode().Perm()&0o700 != 0o700 {
					return os.Chmod(path, info.Mode().Perm()|0o700)
				}
			}
			return nil
		})
		if err != nil {
			t.Errorf("unlock disposable replicas: %v", err)
		}
	})
	return root
}

// run executes s against both engines over l and compares their outcomes.
func (l lane) run(t *testing.T, s Scenario) {
	t.Helper()
	if l.remote {
		// Skip before fixture setup, so a host without SSH reports a skip rather than a fixture failure.
		requireSSH(t)
	}
	all := engines(t)
	ref, port := all[0], all[1]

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
	prepareProfiles(t, s.Profiles, ra1, l.root(ref, rb1), st1)
	prepareProfiles(t, s.Profiles, ra2, l.root(port, rb2), st2)

	for i, step := range s.Steps {
		runRef := func() (string, int) { return l.runOne(t, ref, ra1, rb1, st1, step.Flags, step.Input) }
		runGo := func() (string, int) { return l.runOne(t, port, ra2, rb2, st2, step.Flags, step.Input) }
		refAudit := captureMoveAudit(t, step.Expect.Moves, st1, true)
		goAudit := captureMoveAudit(t, step.Expect.Moves, st2, false)
		movesRef := captureMoves(t, step.Moves, ra1, rb1)
		movesGo := captureMoves(t, step.Moves, ra2, rb2)
		applyOps(ra1, rb1, step.Ops)
		applyOps(ra2, rb2, step.Ops)
		beforeRef := [2]map[string]string{snapshot(t, ra1, nil), snapshot(t, rb1, nil)}
		beforeGo := [2]map[string]string{snapshot(t, ra2, nil), snapshot(t, rb2, nil)}
		outRef, codeRef := runRef()
		outGo, codeGo := runGo()

		checkSyncInvariants(t, step.Invariants, beforeRef, ra1, rb1, st1, codeRef, runRef)
		checkSyncInvariants(t, step.Invariants, beforeGo, ra2, rb2, st2, codeGo, runGo)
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
		checkTransferTemp(t, sr, step.ReferenceTransferTemp, `[0-9a-f]{32}`, "600", "reference")
		if l.remote {
			// Remote staging survives a completed data transfer when properties
			// fail, so a later process can reuse verified bytes (C-XFER-1.2).
			checkTransferTemp(t, sg, step.ReferenceTransferTemp, `[0-9a-f]{1,16}\.[0-9a-f]{1,16}`, "644", "port remote")
		}
		if !reflect.DeepEqual(sr, sg) || !reflect.DeepEqual(sa1, sa2) {
			t.Errorf("step %d %s: trees differ\nref a=%v b=%v\ngo a=%v b=%v",
				i, step.Name, sa1, sr, sa2, sg)
		}
	}
}

func compareOwnership(t *testing.T, paths []string, ra1, rb1, ra2, rb2 string) {
	t.Helper()
	for _, roots := range [][2]string{{ra1, ra2}, {rb1, rb2}} {
		for _, rel := range paths {
			var reference, port unix.Stat_t
			must(t, unix.Stat(filepath.Join(roots[0], rel), &reference))
			must(t, unix.Stat(filepath.Join(roots[1], rel), &port))
			if reference.Uid != port.Uid || reference.Gid != port.Gid {
				t.Errorf("%s ownership differs: ref=%d:%d go=%d:%d", rel, reference.Uid, reference.Gid, port.Uid, port.Gid)
			}
		}
	}
}

func checkDecisionCount(t *testing.T, want *int, reference, port []string) {
	t.Helper()
	if want == nil {
		return
	}
	if len(reference) != *want {
		t.Errorf("ref decision count=%d want=%d: %v", len(reference), *want, reference)
	}
	if len(port) != *want {
		t.Errorf("go decision count=%d want=%d: %v", len(port), *want, port)
	}
}

func compareXattrs(t *testing.T, paths []string, ra1, rb1, ra2, rb2 string) {
	t.Helper()
	read := func(root string) map[string]string {
		attrs := map[string]string{}
		for _, rel := range paths {
			p := filepath.Join(root, rel)
			n, err := unix.Listxattr(p, nil)
			must(t, err)
			names := make([]byte, n)
			n, err = unix.Listxattr(p, names)
			must(t, err)
			for name := range strings.SplitSeq(string(names[:n]), "\x00") {
				if name == "" {
					continue
				}
				size, err := unix.Getxattr(p, name, nil)
				must(t, err)
				value := make([]byte, size)
				size, err = unix.Getxattr(p, name, value)
				must(t, err)
				attrs[rel+":"+name] = hex.EncodeToString(value[:size])
			}
		}
		return attrs
	}
	for _, roots := range [][2]string{{ra1, ra2}, {rb1, rb2}} {
		a, b := read(roots[0]), read(roots[1])
		if !reflect.DeepEqual(a, b) {
			t.Errorf("extended attributes differ\nref=%v\ngo=%v", a, b)
		}
	}
}

// A propagated move preserves file identity, which a copy/delete would lose.
func captureMoves(t *testing.T, checks []MoveCheck, ra, rb string) func() {
	t.Helper()
	type captured struct {
		before      os.FileInfo
		destination string
	}
	var saved []captured
	for _, check := range checks {
		root := ra
		if check.Side == 2 {
			root = rb
		} else if check.Side != 1 {
			t.Fatalf("invalid move side %d", check.Side)
		}
		before, err := os.Lstat(filepath.Join(root, check.From))
		must(t, err)
		saved = append(saved, captured{before, filepath.Join(root, check.To)})
	}
	return func() {
		for _, item := range saved {
			after, err := os.Lstat(item.destination)
			if err != nil {
				t.Errorf("propagated move %s: %v", item.destination, err)
				continue
			}
			if !os.SameFile(item.before, after) {
				t.Errorf("%s was copied instead of moved", item.destination)
			}
		}
	}
}

func compareBackups(t *testing.T, st1, st2, name string) {
	t.Helper()
	read := func(st string) map[string]string {
		p := filepath.Join(st, name)
		if _, err := os.Stat(p); os.IsNotExist(err) {
			return map[string]string{}
		}
		return snapshot(t, p, nil)
	}
	a, b := read(st1), read(st2)
	if !reflect.DeepEqual(a, b) {
		t.Errorf("%s trees differ\nref=%v\ngo=%v", name, a, b)
	}
}

func checkFiles(t *testing.T, checks []FileCheck, ra, rb, st string) {
	t.Helper()
	for _, check := range checks {
		roots := map[int]string{1: ra, 2: rb, 3: filepath.Join(st, "backup"), 4: st, 5: filepath.Join(st, "remote-backup")}
		root, ok := roots[check.Side]
		if !ok {
			t.Fatalf("invalid check side %d", check.Side)
		}
		p := filepath.Join(root, filepath.FromSlash(check.Path))
		info, err := os.Lstat(p)
		if check.Kind == "absent" {
			if !os.IsNotExist(err) {
				t.Errorf("%s: expected absence, got %v", p, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		switch check.Kind {
		case "symlink":
			if info.Mode()&os.ModeSymlink == 0 {
				t.Errorf("%s: expected symbolic link", p)
				continue
			}
			target, err := os.Readlink(p)
			if err != nil || target != check.Data {
				t.Errorf("%s: link target=%q err=%v, want %q", p, target, err, check.Data)
			}
		case "directory":
			if !info.IsDir() {
				t.Errorf("%s: expected directory", p)
			}
		case "file", "match":
			if !info.Mode().IsRegular() {
				t.Errorf("%s: expected regular file", p)
				continue
			}
			if check.Data != "" || check.Kind == "match" {
				data, err := os.ReadFile(p)
				if err != nil {
					t.Errorf("%s: %v", p, err)
					continue
				}
				matches := string(data) == check.Data
				if check.Kind == "match" {
					pattern, err := regexp.Compile(check.Data)
					must(t, err)
					matches = pattern.Match(data)
				}
				if !matches {
					t.Errorf("%s: content=%q err=%v, want %q", p, data, err, check.Data)
				}
			}
		default:
			t.Fatalf("unknown check kind %q", check.Kind)
		}
	}
}
