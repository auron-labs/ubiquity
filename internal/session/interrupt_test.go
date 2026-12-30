package session

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
)

// cancelOn cancels a run once its output contains marker.
type cancelOn struct {
	output bytes.Buffer // not embedded: its WriteString would bypass Write
	marker string
	cancel context.CancelFunc
}

func (c *cancelOn) Write(p []byte) (int, error) {
	n, err := c.output.Write(p)
	if strings.Contains(c.output.String(), c.marker) {
		c.cancel()
	}
	return n, err
}

func TestCancelStopsPropagation(t *testing.T) {
	for _, tc := range []struct {
		name, marker, summary string
		copied                []string
	}{
		{"before the first item", "Propagating updates", "0 items transferred, 0 skipped, 0 failed, 2 not started", nil},
		{"during a copy", "[BGN]", "0 items transferred, 0 skipped, 1 failed, 1 not started", nil},
		{"between items", "[END]", "1 item transferred, 0 skipped, 0 failed, 1 not started", []string{"d/f"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ra, rb, st := setup(t)
			if err := os.Mkdir(filepath.Join(ra, "d"), 0o755); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(ra, "d", "f"), "first")
			writeFile(t, filepath.Join(ra, "g"), "second")

			out := &cancelOn{marker: tc.marker}
			ctx, s := loadBatch(t, out, ra, rb, st, nil)
			ctx, out.cancel = context.WithCancel(ctx)
			defer out.cancel()
			if code := Run(ctx, s, out, out); code != core.ExitFatal {
				t.Fatalf("exit %d\n%s", code, out.output.String())
			}
			if log := out.output.String(); !strings.Contains(log, tc.summary) || !strings.Contains(log, "Terminated!") {
				t.Fatalf("missing summary %q\n%s", tc.summary, log)
			}
			entries, err := os.ReadDir(rb)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != len(tc.copied) {
				t.Fatalf("destination holds %v, want %v", entries, tc.copied)
			}
			// History covers exactly what was copied: removing a copied file
			// propagates as a deletion instead of copying it back.
			for _, p := range tc.copied {
				if err := os.Remove(filepath.Join(ra, p)); err != nil {
					t.Fatal(err)
				}
			}
			if code, log := runSync(t, ra, rb, st, nil); code != core.ExitPerfect {
				t.Fatalf("rerun exit %d\n%s", code, log)
			}
			for _, p := range tc.copied {
				if _, err := os.Lstat(filepath.Join(rb, p)); !os.IsNotExist(err) {
					t.Fatalf("%s: deletion not propagated: %v", p, err)
				}
			}
			if got := readFile(t, filepath.Join(rb, "g")); got != "second" {
				t.Fatalf("g = %q", got)
			}
		})
	}
}
