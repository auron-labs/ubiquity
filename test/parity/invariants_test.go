package parity

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/selftest"
)

func ignoredInvariantPath(path string, ignored []string) bool {
	for _, prefix := range ignored {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

func invariantErrors(policy *selftest.Invariants, before, after [2]map[string]string, backups map[string]string) []string {
	var errors []string
	for side, tree := range after {
		for path := range tree {
			name := filepath.Base(path)
			if strings.HasPrefix(name, ".unison.") && strings.HasSuffix(name, ".tmp") {
				if _, existed := before[side][path]; !existed {
					errors = append(errors, fmt.Sprintf("side %d: leftover transfer temp %s", side+1, path))
				}
			}
		}
	}
	if policy == nil {
		return errors
	}
	filtered := [2]map[string]string{{}, {}}
	for side, tree := range after {
		for path, value := range tree {
			if !ignoredInvariantPath(path, policy.Ignored) {
				filtered[side][path] = value
			}
		}
		for path, value := range before[side] {
			if !strings.HasPrefix(value, "F|") || value == tree[path] || ignoredInvariantPath(path, policy.Ignored) {
				continue
			}
			chosen := slices.Contains(policy.Discard, path)
			// Modes may change in a backup; require the exact old file bytes.
			content := strings.SplitN(value, "|", 3)[2]
			for _, backup := range backups {
				fields := strings.SplitN(backup, "|", 3)
				if len(fields) == 3 && fields[0] == "F" && fields[2] == content {
					chosen = true
				}
			}
			// A permission-only update does not overwrite file contents.
			fields := strings.SplitN(tree[path], "|", 3)
			if len(fields) == 3 && fields[0] == "F" && fields[2] == content {
				chosen = true
			}
			if !chosen {
				errors = append(errors, fmt.Sprintf("side %d: %s lost old bytes without backup or deliberate discard", side+1, path))
			}
		}
	}
	if !reflect.DeepEqual(filtered[0], filtered[1]) {
		errors = append(errors, "replicas have not converged outside declared ignored paths")
	}
	return errors
}

// checkSyncInvariants has no reference-binary dependency; each engine is checked
// against its own pre-sync state. Successful steps always check new temp leaks.
func checkSyncInvariants(t *testing.T, policy *selftest.Invariants, before [2]map[string]string, a, b, state string, code int, rerun func() (string, int)) {
	t.Helper()
	if code != 0 {
		if policy != nil {
			t.Errorf("invariant step did not succeed: exit %d", code)
		}
		return
	}
	after := [2]map[string]string{snapshot(t, a, nil), snapshot(t, b, nil)}
	backups := map[string]string{}
	if policy != nil {
		for _, name := range []string{"backup", "remote-backup"} {
			path := filepath.Join(state, name)
			if _, err := os.Stat(path); os.IsNotExist(err) {
				continue
			}
			for path, value := range snapshot(t, path, nil) {
				backups[name+"/"+path] = value
			}
		}
	}
	for _, message := range invariantErrors(policy, before, after, backups) {
		t.Error(message)
	}
	if policy == nil {
		return
	}
	output, code := rerun()
	if code != 0 || len(decisions(output)) != 0 {
		t.Errorf("second sync is not idle: exit=%d\n%s", code, output)
	}
	again := [2]map[string]string{snapshot(t, a, nil), snapshot(t, b, nil)}
	if !reflect.DeepEqual(after, again) {
		t.Error("second sync changed replica trees")
	}
}

// normalizationFixture is shared with scripts/test_shadow.py, which checks the
// Python copies of the decision normalizer and invariant checker against it.
//
//go:embed testdata/normalization.json
var normalizationFixture []byte

type fixtureFile [2]string // octal mode, content

type normalizationCases struct {
	Output     string   `json:"output"`
	Decisions  []string `json:"decisions"`
	Invariants []struct {
		Name    string                    `json:"name"`
		Before  [2]map[string]fixtureFile `json:"before"`
		After   [2]map[string]fixtureFile `json:"after"`
		Backups map[string]fixtureFile    `json:"backups"`
		Discard []string                  `json:"discard"`
		Ignored []string                  `json:"ignored"`
		Errors  int                       `json:"errors"`
	} `json:"invariants"`
}

func loadNormalizationFixture(t *testing.T) normalizationCases {
	t.Helper()
	var cases normalizationCases
	must(t, json.Unmarshal(normalizationFixture, &cases))
	return cases
}

func TestInvariantChecks(t *testing.T) {
	tree := func(files map[string]fixtureFile) map[string]string {
		snap := map[string]string{}
		for path, file := range files {
			snap[path] = "F|" + file[0] + "|" + file[1]
		}
		return snap
	}
	for _, tc := range loadNormalizationFixture(t).Invariants {
		before := [2]map[string]string{tree(tc.Before[0]), tree(tc.Before[1])}
		after := [2]map[string]string{tree(tc.After[0]), tree(tc.After[1])}
		errors := invariantErrors(&selftest.Invariants{Ignored: tc.Ignored, Discard: tc.Discard}, before, after, tree(tc.Backups))
		if len(errors) != tc.Errors {
			t.Errorf("%s: errors=%q want %d", tc.Name, errors, tc.Errors)
		}
	}
	// Without a policy only leaked temps are reported.
	before := [2]map[string]string{{"f": "F|644|old"}, {}}
	after := [2]map[string]string{{"f": "F|644|new", ".unison.f.abc.unison.tmp": "F|600|partial"}, {}}
	if errors := invariantErrors(nil, before, after, nil); len(errors) != 1 || !strings.Contains(errors[0], "leftover transfer temp") {
		t.Fatalf("policy-free check = %q", errors)
	}
}

func TestSyncInvariants(t *testing.T) {
	scenario := Scenario{Name: "independent-invariants", Steps: []Step{
		{Name: "create", Ops: []FileOp{{Op: "write", Path: "f", Data: "old", Side: 1}}, Invariants: &selftest.Invariants{}},
		{Name: "overwrite with backup", Ops: []FileOp{{Op: "write", Path: "f", Data: "new value", Side: 2, Mtime: 1700000010}}, Flags: []string{"-backup", "Name *"}, Invariants: &selftest.Invariants{}},
		{Name: "deliberate deletion", Ops: []FileOp{{Op: "rm", Path: "f", Side: 1}}, Flags: []string{"-confirmbigdel=false"}, Invariants: &selftest.Invariants{Discard: []string{"f"}}},
	}}
	for _, l := range lanes {
		t.Run(l.name, func(t *testing.T) { l.run(t, scenario) })
	}
}
