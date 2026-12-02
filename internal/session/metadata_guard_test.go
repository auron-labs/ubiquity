package session

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
)

type editDuringProps struct{ *replica.Local }

func (t *editDuringProps) SetProps(abs string, src core.Props, o *replica.PropOpts) (*scan.Info, error) {
	if _, err := t.Local.SetProps(abs, src, o); err != nil {
		return nil, err
	}
	if err := os.WriteFile(abs, []byte("independent edit"), 0o600); err != nil {
		return nil, err
	}
	return t.Lstat(abs)
}

func TestMetadataPropagationPreservesConcurrentContent(t *testing.T) {
	for _, phase := range []string{"before", "during"} {
		t.Run(phase, func(t *testing.T) {
			a, b, st := setup(t)
			writeFile(t, filepath.Join(a, "f"), "original")
			if err := os.Chmod(filepath.Join(a, "f"), 0o644); err != nil {
				t.Fatal(err)
			}
			if code, out := runSync(t, a, b, st, nil); code != 0 {
				t.Fatalf("seed %d: %s", code, out)
			}
			if err := os.Chmod(filepath.Join(a, "f"), 0o600); err != nil {
				t.Fatal(err)
			}
			run, items := prepareRun(t, a, b, st, nil)
			if len(items) != 1 {
				t.Fatalf("items: %+v", items)
			}
			if phase == "before" {
				writeFile(t, filepath.Join(b, "f"), "independent edit")
			} else {
				run.targets[1] = &editDuringProps{run.targets[1].(*replica.Local)}
			}
			result := run.propagateItem(context.Background(), items[0])
			if result.Err == nil {
				t.Fatal("metadata action accepted and archived concurrently changed content")
			}
			if got := readFile(t, filepath.Join(b, "f")); got != "independent edit" {
				t.Fatalf("content lost: %q", got)
			}
			code, out := runSync(t, a, b, st, nil)
			if code != core.ExitSkippy {
				t.Fatalf("archive hid edit: %d %s", code, out)
			}
		})
	}
}
