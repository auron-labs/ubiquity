package session

import (
	"context"
	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"os"
	"path/filepath"
	"testing"
)

type editDuringProps struct{ *replica.Local }

func (t *editDuringProps) SetProps(abs string, src core.Props, o *replica.PropOpts) (*scan.Info, error) {
	if _, err := t.Local.SetProps(abs, src, o); err != nil {
		return nil, err
	}
	if err := os.WriteFile(abs, []byte("independent edit"), 0600); err != nil {
		return nil, err
	}
	return t.Local.Lstat(abs)
}
func TestMetadataPropagationPreservesConcurrentContent(t *testing.T) {
	for _, phase := range []string{"before", "during"} {
		t.Run(phase, func(t *testing.T) {
			a, b, st := setup(t)
			writeFile(t, filepath.Join(a, "f"), "original")
			os.Chmod(filepath.Join(a, "f"), 0644)
			if code, out := runSync(t, a, b, st, nil); code != 0 {
				t.Fatalf("seed %d: %s", code, out)
			}
			os.Chmod(filepath.Join(a, "f"), 0600)
			s, at, bt, sa, sb, arch, items := preparePropagation(t, a, b, st)
			if len(items) != 1 {
				t.Fatalf("items: %+v", items)
			}
			var target replica.Target = bt
			if phase == "before" {
				writeFile(t, filepath.Join(b, "f"), "independent edit")
			} else {
				target = &editDuringProps{bt}
			}
			result := propagateItem(context.Background(), s, at, target, items[0], sa, sb, arch)
			arch.Close()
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
