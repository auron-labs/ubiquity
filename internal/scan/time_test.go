package scan

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/state"
)

// An entry archived without times reports a property change when times are
// enabled, even if the file is untouched; one archived with times does not.
func TestDetectReportsPropertiesForEntryArchivedWithoutTimes(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "f")
	if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	opt := &Options{PS: core.PropsSync{Times: true, PermMask: 0o7777}, FastCheck: true, ScanStart: time.Now()}
	snap, errs, err := Tree(root, nil, opt)
	if err != nil || len(errs) != 0 {
		t.Fatalf("scan: %v %v", err, errs)
	}
	fp, err := Fingerprint(path)
	if err != nil {
		t.Fatal(err)
	}
	stamp, stampVal := StampFor(snap["f"], opt.IgnoreInodeNumbers)
	for _, archivedSynced := range []bool{false, true} {
		entry := &state.Entry{Replica: 1, Path: "f", Typ: core.File, Desc: snap["f"].Desc, Fp: fp, StampKind: stamp, StampVal: stampVal}
		entry.Desc.TimeSynced = archivedSynced
		res := Detect(root, snap, nil, map[string]*state.Entry{"f": entry}, opt)
		ui := res.Updates["f"]
		if archivedSynced {
			if ui != nil {
				t.Fatalf("archived with times: unexpected update %+v", ui)
			}
			continue
		}
		if ui == nil || ui.New.Typ != core.File || ui.New.Change != core.ContentsSame {
			t.Fatalf("archived without times: update %+v, want properties change", ui)
		}
		if res.ArchFix["f"] != nil && res.ArchFix["f"].Desc.TimeSynced {
			t.Fatal("refreshing an archive entry must keep it NotSynced")
		}
	}
}
