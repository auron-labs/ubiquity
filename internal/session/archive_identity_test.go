package session

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/state"
)

func TestArchiveHostIdentityAndAliases(t *testing.T) {
	for _, alias := range []bool{false, true} {
		t.Run(map[bool]string{false: "new-host", true: "aliased-host"}[alias], func(t *testing.T) {
			a, b, st := setup(t)
			writeFile(t, filepath.Join(a, "f"), "base")
			writeFile(t, filepath.Join(a, "keep"), "keep")
			run := func(ov prefs.CliOverrides) {
				t.Helper()
				ov["batch"] = []string{"true"}
				s, err := Load(context.Background(), st, []string{a, b}, ov)
				if err != nil {
					t.Fatal(err)
				}
				var out bytes.Buffer
				if code := Run(context.Background(), s, &out, &out); code != 0 {
					t.Fatalf("sync=%d %s", code, out.String())
				}
			}
			run(prefs.CliOverrides{"clienthostname": {"old-host"}})
			if err := os.Remove(filepath.Join(a, "f")); err != nil {
				t.Fatal(err)
			}
			ov := prefs.CliOverrides{"clienthostname": {"new-host"}}
			if alias {
				for _, path := range []string{a, b} {
					ov["rootalias"] = append(ov["rootalias"], replica.ArchiveRootName("new-host", path)+" -> "+replica.ArchiveRootName("old-host", path))
				}
			}
			run(ov)
			for _, root := range []string{a, b} {
				_, err := os.Stat(filepath.Join(root, "f"))
				if alias && !os.IsNotExist(err) || !alias && err != nil {
					t.Errorf("f after host change (alias=%v): %v", alias, err)
				}
			}
		})
	}
}

func TestLegacyArchiveUpgradeKeepsOpenDatabase(t *testing.T) {
	a, b, st := setup(t)
	writeFile(t, filepath.Join(a, "f"), "base")
	writeFile(t, filepath.Join(a, "keep"), "keep")
	if code, out := runSync(t, a, b, st, nil); code != 0 {
		t.Fatal(code, out)
	}
	current := ArchivePath(st, a, b)
	archive, err := state.Open(current)
	if err != nil {
		t.Fatal(err)
	}
	if err := archive.SetMeta("root1", a); err != nil {
		t.Fatal(err)
	}
	if err := archive.SetMeta("root2", b); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	legacy := orderedArchivePath(st, a, b)
	if err := os.Rename(current, legacy); err != nil {
		t.Fatal(err)
	}
	observer, err := state.Open(legacy)
	if err != nil {
		t.Fatal(err)
	}
	defer observer.Close()
	before, err := os.Stat(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(a, "f")); err != nil {
		t.Fatal(err)
	}
	if code, out := runSync(t, b, a, st, nil); code != 0 {
		t.Fatal(code, out)
	}
	after, err := os.Stat(current)
	if err != nil || !os.SameFile(before, after) {
		t.Fatalf("legacy archive replaced: %v", err)
	}
	if entries, err := observer.Load(1); err != nil || entries["f"] != nil {
		t.Fatalf("open legacy database did not observe deletion: %v %v", entries["f"], err)
	}
	if _, err := os.Stat(filepath.Join(b, "f")); !os.IsNotExist(err) {
		t.Fatalf("deletion history lost: %v", err)
	}
}
