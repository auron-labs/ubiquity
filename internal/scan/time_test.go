package scan

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/state"
)

func TestSameTimeFractionalSeconds(t *testing.T) {
	for _, tc := range []struct {
		name         string
		a, b         int64
		synced, want bool
	}{
		{"truncated seconds", 1000100000000, 1001900000000, true, true},
		{"two seconds", 1000100000000, 1002100000000, true, false},
		{"negative truncation", -1900000000, 100000000, true, true},
		{"rounded equal", 2000000000000000001, 2000000000000000002, false, true},
		{"DST", 1000000000, 3601000000000, false, true},
		{"fractional DST mismatch", 1000000001, 3601000000000, false, false},
		{"unsynced fractional drift", 1000100000000, 1001900000000, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := core.SameTime(tc.a, tc.b, tc.synced); got != tc.want {
				t.Fatalf("SameTime(%d, %d, %t) = %t, want %t", tc.a, tc.b, tc.synced, got, tc.want)
			}
		})
	}
}

func TestSimilarSyncedAndNotSyncedTimes(t *testing.T) {
	synced := func(mtime int64) core.Props { return core.Props{Mtime: mtime, TimeSynced: true} }
	notSynced := func(mtime int64) core.Props { return core.Props{Mtime: mtime} }
	for _, tc := range []struct {
		name  string
		times bool
		a, b  core.Props
		want  bool
	}{
		{"synced within a second", true, synced(1000100000000), synced(1001900000000), true},
		{"synced two seconds apart", true, synced(1000100000000), synced(1002100000000), false},
		{"not synced always similar", true, notSynced(1000000000), notSynced(9000000000), true},
		{"synced against not synced", true, synced(1000000000), notSynced(1000000000), false},
		{"not synced against synced", true, notSynced(1000000000), synced(1000000000), false},
		{"times off ignores the distinction", false, synced(1000000000), notSynced(9000000000), true},
		{"times off ignores synced differences", false, synced(1000000000), synced(9000000000), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := (core.PropsSync{Times: tc.times}).Similar(tc.a, tc.b); got != tc.want {
				t.Fatalf("Similar = %t, want %t", got, tc.want)
			}
		})
	}
}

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
	stamp, stampVal := StampFor(snap["f"], opt)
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
