package session

import (
	"bytes"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
)

func TestSilentReportPreservesConflictsAndProblems(t *testing.T) {
	var out bytes.Buffer
	r := &syncRun{Settings: &Settings{Silent: true, Terse: true}, out: &out}
	r.report([]core.ReconItem{
		{Path: "copied", Direction: core.Replica1ToReplica2},
		{Path: "conflicted", Direction: core.Conflict},
		{Path: "unreadable", Problem: "permission denied"},
	})
	for _, want := range []string{"<-?->", "conflicted", "unreadable", "permission denied"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %q", want, out.String())
		}
	}
	for _, unwanted := range []string{"copied", "will be synced", "skipped"} {
		if strings.Contains(out.String(), unwanted) {
			t.Errorf("unexpected %q in %q", unwanted, out.String())
		}
	}
}
