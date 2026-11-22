package session

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/testcases"
)

func TestSelfTestRootRefusalPreservesContents(t *testing.T) {
	a, b, dir := setup(t)
	for _, root := range []string{a, b} {
		writeFile(t, filepath.Join(root, "sentinel"), "preserve")
	}
	s, err := Load(context.Background(), dir, []string{a, b}, prefs.CliOverrides{}, prefs.LoadOptions{IgnoreProfile: true})
	if err != nil {
		t.Fatal(err)
	}
	s.R1.Raw, s.R2.Raw = "plain-a", "plain-b"
	var output bytes.Buffer
	if code := RunSelfTests(context.Background(), s, nil, &output, &output); code != 3 || !strings.Contains(output.String(), "both roots include") {
		t.Fatalf("selftest refusal: %d %s", code, output.String())
	}
	for _, root := range []string{a, b} {
		if readFile(t, filepath.Join(root, "sentinel")) != "preserve" {
			t.Fatal("refusal changed replica")
		}
	}
}

func TestSelfTestDetectsIncorrectExpectedContents(t *testing.T) {
	a, b, dir := setup(t)
	s, err := Load(context.Background(), dir, []string{a, b}, prefs.CliOverrides{}, prefs.LoadOptions{IgnoreProfile: true})
	if err != nil {
		t.Fatal(err)
	}
	targets := [2]replica.Target{&replica.Local{RootPath: a}, &replica.Local{RootPath: b}}
	backups := [2]string{filepath.Join(dir, "backup-a"), filepath.Join(dir, "backup-b")}
	scenario := testcases.Scenario{Name: "sensitivity", Init: []testcases.FileOp{{Op: "write", Path: "file", Data: "actual payload", Side: 1}}, Steps: []testcases.Step{{Name: "copy", Expect: testcases.Expect{Code: 0}, Checks: []testcases.FileCheck{{Side: 2, Path: "file", Kind: "file", Data: "incorrect expected payload"}}}}}
	err = runSelfTestCase(context.Background(), s, nil, targets, backups, filepath.Join(dir, "history"), scenario)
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
	err = selfTestOps([2]replica.Target{target, target}, []testcases.FileOp{{Op: "write", Path: "file", Data: "new", Side: 1}, {Op: "append", Path: "file", Data: " suffix", Side: 1}})
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) || after.Mode().Perm() != before.Mode().Perm() || readFile(t, path) != "new suffix" {
		t.Fatal("fixture edits replaced the inode, changed permissions or lost contents")
	}
}
