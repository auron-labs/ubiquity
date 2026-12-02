package session

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/state"
)

func restoreLegacyArchive(t *testing.T, current, legacy, first, second string) {
	t.Helper()
	stored1, stored2, err := state.ReadRoots(current)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := state.Open(current, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := archive.BindRoots(first, second, stored1, stored2); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(current, legacy); err != nil {
		t.Fatal(err)
	}
}

func runArchiveAliases(t *testing.T, a, b, st string, aliases []string) (int, string) {
	t.Helper()
	s, err := Load(context.Background(), st, []string{a, b}, prefs.CliOverrides{"batch": {"true"}, "rootalias": aliases})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	code := Run(context.Background(), s, &out, &out)
	return code, out.String()
}

func TestRelocatedLegacyArchiveKeepsOpenDatabase(t *testing.T) {
	for moved := 1; moved <= 3; moved++ {
		for _, reversed := range []bool{false, true} {
			t.Run(fmt.Sprintf("moved-%d/reversed-%t", moved, reversed), func(t *testing.T) {
				a, b, st := setup(t)
				writeFile(t, filepath.Join(a, "f"), "base")
				writeFile(t, filepath.Join(a, "keep"), "keep")
				if code, out := runSync(t, a, b, st, nil); code != 0 {
					t.Fatal(code, out)
				}
				current, legacy := archivePath(t, st, a, b), orderedArchivePath(st, a, b)
				restoreLegacyArchive(t, current, legacy, a, b)
				before, err := os.Stat(legacy)
				if err != nil {
					t.Fatal(err)
				}
				observer, err := state.Open(legacy, false)
				if err != nil {
					t.Fatal(err)
				}
				defer observer.Close()
				aliases := []string{}
				for bit, root := range []*string{&a, &b} {
					if moved&(1<<bit) == 0 {
						continue
					}
					old := *root
					*root += "-moved"
					if err := os.Rename(old, *root); err != nil {
						t.Fatal(err)
					}
					host := core.CanonicalHostName()
					aliases = append(aliases, replica.ArchiveRootName(host, *root)+" -> "+replica.ArchiveRootName(host, old))
				}
				if err := os.Remove(filepath.Join(a, "f")); err != nil {
					t.Fatal(err)
				}
				first, second := a, b
				if reversed {
					first, second = second, first
				}
				for range 2 {
					if code, out := runArchiveAliases(t, first, second, st, aliases); code != 0 {
						t.Fatal(code, out)
					}
					if _, err := os.Stat(filepath.Join(b, "f")); !os.IsNotExist(err) {
						t.Fatalf("deletion history lost: %v", err)
					}
				}
				after, err := os.Stat(current)
				if err != nil || !os.SameFile(before, after) {
					t.Fatalf("legacy database replaced: %v", err)
				}
				if entries, err := observer.Load(1); err != nil || entries["f"] != nil || entries["keep"] == nil {
					t.Fatalf("open legacy history not preserved: %v %v", entries, err)
				}
			})
		}
	}
}

func TestCrossedLegacyAliasesPreserveReplicaOrientation(t *testing.T) {
	a, b, st := setup(t)
	writeFile(t, filepath.Join(a, "f"), "base")
	if code, out := runSync(t, a, b, st, nil); code != 0 {
		t.Fatal(code, out)
	}
	current := archivePath(t, st, a, b)
	restoreLegacyArchive(t, current, orderedArchivePath(st, a, b), a, b)
	first := replica.ArchiveRootName(core.CanonicalHostName(), a)
	second := replica.ArchiveRootName(core.CanonicalHostName(), b)
	if code, out := runArchiveAliases(t, a, b, st, []string{first + " -> " + second, second + " -> " + first}); code != 0 {
		t.Fatal(code, out)
	}
	got1, got2, err := state.ReadRoots(current)
	if err != nil || got1 != first || got2 != second {
		t.Fatalf("stored replica orientation changed: %q %q %v", got1, got2, err)
	}
}

func TestRelocatedLegacyDuplicatesFailBeforeChangingHistory(t *testing.T) {
	a, b, st := setup(t)
	writeFile(t, filepath.Join(a, "f"), "base")
	if code, out := runSync(t, a, b, st, nil); code != 0 {
		t.Fatal(code, out)
	}
	current, legacy := archivePath(t, st, a, b), orderedArchivePath(st, a, b)
	restoreLegacyArchive(t, current, legacy, a, b)
	data, err := os.ReadFile(legacy)
	if err != nil {
		t.Fatal(err)
	}
	duplicate := orderedArchivePath(st, b, a)
	if err := os.WriteFile(duplicate, data, 0o600); err != nil {
		t.Fatal(err)
	}
	old := a
	a += "-moved"
	if err := os.Rename(old, a); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(a, "f")); err != nil {
		t.Fatal(err)
	}
	host := core.CanonicalHostName()
	alias := replica.ArchiveRootName(host, a) + " -> " + replica.ArchiveRootName(host, old)
	if code, out := runArchiveAliases(t, a, b, st, []string{alias}); code != 3 || !strings.Contains(out, "two archives") {
		t.Fatalf("ambiguous history selected: %d %s", code, out)
	}
	if readFile(t, filepath.Join(b, "f")) != "base" {
		t.Fatal("replica changed before history ambiguity was resolved")
	}
	for _, path := range []string{legacy, duplicate} {
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("legacy archive changed: %s %v", path, err)
		}
	}
	if _, err := os.Lstat(current); !os.IsNotExist(err) {
		t.Fatalf("canonical archive created before ambiguity was resolved: %v", err)
	}
}
