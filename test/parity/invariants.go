package parity

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/testcases"
)

func ignoredInvariantPath(path string, ignored []string) bool {
	for _, prefix := range ignored {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

func invariantErrors(policy *testcases.Invariants, before, after [2]map[string]string, backups map[string]string) []string {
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
			chosen := false
			for _, allowed := range policy.Discard {
				if allowed == path {
					chosen = true
				}
			}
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
func checkSyncInvariants(t *testing.T, policy *testcases.Invariants, before [2]map[string]string, a, b, state string, code int, rerun func() (string, int)) {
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
