package scan

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/state"
)

// Under links=false, Detect asks the replica through opt.Lstat whether an
// archived path is now a skipped symlink: a remote root is not on this disk.
func TestDetectLinksOffStatsTheReplica(t *testing.T) {
	root := filepath.Join(t.TempDir(), "remote-only")
	arch := map[string]*state.Entry{
		"":     {Typ: core.Dir},
		"link": {Path: "link", Typ: core.Symlink, Link: "target"},
		"gone": {Path: "gone", Typ: core.File},
	}
	snap := map[string]*Info{"": {Typ: core.Dir}}
	opt := &Options{LinksOff: true, Lstat: func(abs string) (*Info, error) {
		if abs == filepath.Join(root, "link") {
			return &Info{Typ: core.Symlink, Link: "target"}, nil
		}
		return nil, os.ErrNotExist
	}}
	r := Detect(root, snap, map[string]error{}, arch, opt)
	if r.Updates["link"] != nil {
		t.Fatalf("skipped symlink detected as %+v", r.Updates["link"])
	}
	if ui := r.Updates["gone"]; ui == nil || ui.New.Typ != core.Absent {
		t.Fatalf("deletion not detected: %+v", ui)
	}
}
