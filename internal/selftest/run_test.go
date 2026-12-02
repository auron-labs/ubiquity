package selftest

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/session"
)

func roots(t *testing.T) (a, b, state string) {
	t.Helper()
	base := t.TempDir()
	a, b, state = filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
	for _, dir := range []string{a, b, state} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return a, b, state
}

func load(t *testing.T, state, a, b string) *session.Settings {
	t.Helper()
	s, err := session.Load(context.Background(), state, []string{a, b}, prefs.CliOverrides{}, prefs.LoadOptions{IgnoreProfile: true})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSelfTestRootRefusalPreservesContents(t *testing.T) {
	a, b, dir := roots(t)
	for _, root := range []string{a, b} {
		if err := os.WriteFile(filepath.Join(root, "sentinel"), []byte("preserve"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := load(t, dir, a, b)
	s.R1.Raw, s.R2.Raw = "plain-a", "plain-b"
	var output bytes.Buffer
	if code := Run(context.Background(), s, nil, &output, &output); code != 3 || !strings.Contains(output.String(), "both roots include") {
		t.Fatalf("selftest refusal: %d %s", code, output.String())
	}
	for _, root := range []string{a, b} {
		if data, err := os.ReadFile(filepath.Join(root, "sentinel")); err != nil || string(data) != "preserve" {
			t.Fatalf("refusal changed replica: %q %v", data, err)
		}
	}
}

func TestSelfTestDetectsIncorrectExpectedContents(t *testing.T) {
	a, b, dir := roots(t)
	s := load(t, dir, a, b)
	targets := [2]replica.Target{&replica.Local{RootPath: a}, &replica.Local{RootPath: b}}
	backups := [2]string{filepath.Join(dir, "backup-a"), filepath.Join(dir, "backup-b")}
	scenario := Scenario{Name: "sensitivity", Init: []FileOp{{Op: "write", Path: "file", Data: "actual payload", Side: 1}}, Steps: []Step{{Name: "copy", Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "file", Kind: "file", Data: "incorrect expected payload"}}}}}
	err := runCase(context.Background(), s, nil, targets, backups, filepath.Join(dir, "history"), scenario)
	if err == nil || !strings.Contains(err.Error(), "does not match expected") {
		t.Fatalf("incorrect assertion passed: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(b, "file"))
	if err != nil || string(data) != "actual payload" {
		t.Fatalf("sensitivity check did not execute propagation: %q %v", data, err)
	}
}

func TestSelfTestEditsPreserveInodesAndPermissions(t *testing.T) {
	a := t.TempDir()
	path := filepath.Join(a, "file")
	if err := os.WriteFile(path, []byte("old"), 0o640); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	target := &replica.Local{RootPath: a}
	err = applyOps([2]replica.Target{target, target}, []FileOp{{Op: "write", Path: "file", Data: "new", Side: 1}, {Op: "append", Path: "file", Data: " suffix", Side: 1}})
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) || after.Mode().Perm() != before.Mode().Perm() || string(data) != "new suffix" {
		t.Fatal("fixture edits replaced the inode, changed permissions or lost contents")
	}
}
