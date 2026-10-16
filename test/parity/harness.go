// Package parity is the shared scenario corpus and dual-runner harness
// (plan.md §3). Each scenario runs identically against the reference
// Unison binary and this port, then compares: exit codes, reconcile
// decisions (normalized listing lines), and the resulting file trees
// (contents + modes + symlink targets + dir structure). Missing
// reference binary or fixture FAILS — never skips.
package parity

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

// ---- Scenario DSL ---------------------------------------------------------

type FileOp struct {
	Op    string // write | mkdir | symlink | rm | chmod | append
	Path  string
	Data  string // write/append content or symlink target
	Mode  int    // chmod target (octal via int, e.g. 0o600)
	Side  int    // 0 = both roots, 1/2 = only that replica
	Mtime int64  // if != 0, set mtime (unix seconds)
}

type RunSpec struct {
	Flags []string // extra flags for this run (same spellings both binaries)
}

type Expect struct {
	Code  int // expected exit code; -1 = don't check
	Items int // reconcile decision count we can parse; -1 = skip check
}

type Step struct {
	Name   string
	Ops    []FileOp // edits applied between runs
	Flags  []string
	Expect Expect
	// SnapMtime lists tree paths whose mtime (unix seconds) is also
	// recorded in the snapshot comparison. Needed for -times checks:
	// pair it with FileOp.Mtime so both sides start deterministic.
	SnapMtime []string
}

type Scenario struct {
	Name  string
	Init  []FileOp // ops applied to both roots before first run
	Steps []Step
}

// ---- Runner ---------------------------------------------------------------

// refBin locates the reference binary. Missing => fatal (no skips).
func refBin(t *testing.T) string {
	t.Helper()
	if v := os.Getenv("UNISON_REF_BIN"); v != "" {
		return v
	}
	// repo root = ../../.. from this file
	wd, _ := os.Getwd()
	p := filepath.Clean(filepath.Join(wd, "..", "..", ".ref", "unison-src", "src", "unison"))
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
	wd, _ := os.Getwd()
	root := filepath.Clean(filepath.Join(wd, "..", ".."))
	cmd := exec.Command("go", "build", "-o", p, "./cmd/unison")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build go binary: %v\n%s", err, out)
	}
	return p
}

// applyOp performs one filesystem edit.
func applyOp(t *testing.T, root string, op FileOp) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(op.Path))
	switch op.Op {
	case "write":
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(op.Data), 0o644); err != nil {
			t.Fatal(err)
		}
	case "append":
		os.MkdirAll(filepath.Dir(p), 0o755)
		f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		f.WriteString(op.Data)
		f.Close()
	case "mkdir":
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	case "symlink":
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.Symlink(op.Data, p); err != nil {
			t.Fatal(err)
		}
	case "rm":
		os.RemoveAll(p)
	case "chmod":
		if err := os.Chmod(p, os.FileMode(op.Mode)); err != nil {
			t.Fatal(err)
		}
	case "touch":
		now := time.Unix(op.Mtime, 0)
		os.Chtimes(p, now, now)
	}
	if op.Mtime != 0 {
		os.Chtimes(p, time.Unix(op.Mtime, 0), time.Unix(op.Mtime, 0))
	}
}

// snapshot records the resulting tree: rel path -> type|mode|content,
// with an extra |<mtime-unix> field for paths in mtimes (nil = none).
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
			mt = fmt.Sprintf("|%d", info.ModTime().Unix())
		}
		if info.Mode()&os.ModeSymlink != 0 {
			tgt, _ := os.Readlink(p)
			res[rel] = fmt.Sprintf("L|%o%s|%s", info.Mode().Perm(), mt, tgt)
			return nil
		}
		if info.IsDir() {
			res[rel] = fmt.Sprintf("D|%o%s|", info.Mode().Perm(), mt)
			return nil
		}
		b, _ := os.ReadFile(p)
		res[rel] = fmt.Sprintf("F|%o%s|%s", info.Mode().Perm(), mt, string(b))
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
// blank) and the right side collapses to the last token (the path).
// Corpus paths must not contain spaces.
var decisionRe = regexp.MustCompile(`^[ \t]*(?:\S+[ \t]+)*?(<[-=M?]+>?|[-=M?]+>)[ \t]+(.+?)[ \t]*$`)

func decisions(out string) []string {
	var res []string
	for _, ln := range strings.Split(out, "\n") {
		// "Connected [rootA -> rootB]" is not a decision line.
		if strings.HasPrefix(strings.TrimSpace(ln), "Connected") {
			continue
		}
		m := decisionRe.FindStringSubmatch(ln)
		if m == nil {
			continue
		}
		arrow := strings.ReplaceAll(m[1], "=", "-")
		tail := strings.TrimSpace(m[2])
		// Drop a right-side status word the reference prints before the
		// path; the path is the final token either way.
		if i := strings.LastIndexAny(tail, " \t"); i >= 0 {
			tail = tail[i+1:]
		}
		res = append(res, arrow+" "+tail)
	}
	sort.Strings(res)
	return res
}

// runOne executes binary on roots, returns stdout+stderr and exit code.
// Flag tokens "@A"/"@B" expand to that binary's root paths.
func runOne(t *testing.T, bin, ra, rb, st string, flags []string) (string, int) {
	t.Helper()
	exp := make([]string, len(flags))
	for i, f := range flags {
		switch f {
		case "@A":
			exp[i] = ra
		case "@B":
			exp[i] = rb
		default:
			exp[i] = f
		}
	}
	args := append([]string{ra, rb, "-batch", "-ui", "text", "-dumbtty"}, exp...)
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(),
		"UNISON="+st,
		"UNISONLOCALHOSTNAME=parity")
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

// Run executes a scenario against both binaries and compares outcomes.
func Run(t *testing.T, s Scenario) {
	t.Helper()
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
		outRef, codeRef := runOne(t, ref, ra1, rb1, st1, step.Flags)
		outGo, codeGo := runOne(t, gob, ra2, rb2, st2, step.Flags)

		if step.Expect.Code >= 0 {
			if codeRef != step.Expect.Code {
				t.Errorf("step %d %s: ref exit=%d want=%d\n%s", i, step.Name, codeRef, step.Expect.Code, outRef)
			}
			if codeGo != step.Expect.Code {
				t.Errorf("step %d %s: go exit=%d want=%d\n%s", i, step.Name, codeGo, step.Expect.Code, outGo)
			}
		}
		// exit codes must agree between implementations
		if codeRef != codeGo {
			t.Errorf("step %d %s: exit mismatch ref=%d go=%d\nref:\n%s\ngo:\n%s",
				i, step.Name, codeRef, codeGo, outRef, outGo)
		}
		// decision lines must agree
		dr, dg := decisions(outRef), decisions(outGo)
		if strings.Join(dr, "|") != strings.Join(dg, "|") {
			t.Errorf("step %d %s: decisions differ\nref: %v\ngo:  %v\n-- ref out --\n%s\n-- go out --\n%s",
				i, step.Name, dr, dg, outRef, outGo)
		}
		// resulting trees must be identical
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
