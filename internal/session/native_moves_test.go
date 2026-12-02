package session

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/state"
)

func nativeInode(t *testing.T, path string) uint64 {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Sys().(*syscall.Stat_t).Ino
}

type failingMoveTarget struct {
	replica.Target
	from, to            string
	renameErr, propsErr error
}

func (t *failingMoveTarget) Rename(from, to string) error {
	if from == t.from && to == t.to && t.renameErr != nil {
		return t.renameErr
	}
	return t.Target.Rename(from, to)
}

func (t *failingMoveTarget) SetProps(abs string, p core.Props, o *replica.PropOpts) (*scan.Info, error) {
	if t.propsErr != nil {
		return nil, t.propsErr
	}
	return t.Target.SetProps(abs, p, o)
}

func TestNativeMoveFailureBoundaries(t *testing.T) {
	for _, kind := range []string{"cross-device", "permission", "post-rename-properties", "changed-old-path", "created-new-path"} {
		t.Run(kind, func(t *testing.T) {
			a, b, st := setup(t)
			writeFile(t, filepath.Join(a, "old"), "original")
			if code, out := runSync(t, a, b, st, nil); code != 0 {
				t.Fatal(code, out)
			}
			if err := os.Rename(filepath.Join(a, "old"), filepath.Join(a, "new")); err != nil {
				t.Fatal(err)
			}
			s, err := Load(context.Background(), st, []string{a, b}, prefs.CliOverrides{"batch": {"true"}})
			if err != nil {
				t.Fatal(err)
			}
			s.Prop.Rsync = false
			arch, err := state.Open(archivePath(t, st, a, b), false)
			if err != nil {
				t.Fatal(err)
			}
			defer arch.Close()
			left, right := &replica.Local{RootPath: a}, &replica.Local{RootPath: b}
			from, err := left.Lstat(filepath.Join(a, "new"))
			if err != nil {
				t.Fatal(err)
			}
			old, err := right.Lstat(filepath.Join(b, "old"))
			if err != nil {
				t.Fatal(err)
			}
			fp := sha256.Sum256([]byte("original"))
			from.Fp, old.Fp = fp, fp
			it := core.ReconItem{Path: "old", Rc1: core.ReplicaContent{Typ: core.File, Status: core.MovedOut, Size: 8}, Rc2: core.ReplicaContent{Typ: core.File, Status: core.Unchanged, Desc: old.Desc}, Direction: core.Replica1ToReplica2, DefaultDirection: core.Replica1ToReplica2}
			it.Move = &core.Move{Side: 1, Other: core.ReconItem{Path: "new", Rc1: core.ReplicaContent{Typ: core.File, Status: core.Created, Desc: from.Desc, Size: 8}, Rc2: core.ReplicaContent{Typ: core.Absent}}}
			wrapped := &failingMoveTarget{Target: right, from: filepath.Join(b, "old"), to: filepath.Join(b, "new")}
			switch kind {
			case "cross-device":
				wrapped.renameErr = syscall.EXDEV
			case "permission":
				wrapped.renameErr = syscall.EACCES
			case "post-rename-properties":
				wrapped.propsErr = errors.New("property failure")
			case "changed-old-path":
				writeFile(t, filepath.Join(b, "old"), "concurrent edit")
			case "created-new-path":
				writeFile(t, filepath.Join(b, "new"), "concurrent creation")
			}
			run := &syncRun{Settings: s, targets: [2]replica.Target{left, wrapped}, arch: arch, snaps: [2]map[string]*scan.Info{{"new": from}, {"old": old}}, out: io.Discard}
			result := run.propagateItem(context.Background(), it)
			entries, err := arch.Load(2)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "changed-old-path" || kind == "created-new-path" {
				if result.Err == nil || result.Moved || entries["old"] == nil || entries["new"] != nil {
					t.Fatalf("concurrent change advanced move history: %+v %+v", result, entries)
				}
				want := "original"
				if kind == "changed-old-path" {
					want = "concurrent edit"
				} else if readFile(t, filepath.Join(b, "new")) != "concurrent creation" {
					t.Fatal("move overwrote concurrent creation")
				}
				if readFile(t, filepath.Join(b, "old")) != want {
					t.Fatal("move removed concurrent contents")
				}
				return
			}
			if kind == "permission" {
				if !errors.Is(result.Err, syscall.EACCES) || result.Moved || entries["old"] == nil || entries["new"] != nil {
					t.Fatalf("permission failure changed history: %+v %+v", result, entries)
				}
				if _, err := os.Stat(filepath.Join(b, "new")); !os.IsNotExist(err) {
					t.Fatalf("unexpected fallback: %v", err)
				}
				return
			}
			if entries["new"] == nil || entries["old"] != nil || entries["new"].Fp != fp {
				t.Fatalf("completed operation lost common history: %+v", entries)
			}
			if kind == "cross-device" && (!result.OK || result.Moved) {
				t.Fatalf("EXDEV did not use ordinary fallback: %+v", result)
			}
			if kind == "post-rename-properties" && (result.Err == nil || !result.Moved) {
				t.Fatalf("post-rename failure=%+v", result)
			}
			if readFile(t, filepath.Join(b, "new")) != "original" {
				t.Fatal("move changed contents")
			}
		})
	}
}

func TestNativeMovePreservesIdentityAndHistory(t *testing.T) {
	for _, test := range []struct {
		name            string
		revert, reverse bool
	}{{"propagate", false, false}, {"revert", true, false}, {"propagate-reversed-roots", false, true}, {"revert-reversed-roots", true, true}} {
		t.Run(test.name, func(t *testing.T) {
			a, b, state := setup(t)
			writeFile(t, filepath.Join(a, "old"), "original")
			flags := map[string]string{"movesexperimental": "true", "confirmbigdel": "false"}
			if code, out := runSync(t, a, b, state, flags); code != 0 {
				t.Fatal(code, out)
			}
			before := nativeInode(t, filepath.Join(b, "old"))
			moved, final, absent := a, "new", "old"
			if test.revert {
				moved, final, absent = b, "old", "new"
				flags["force"] = a
			}
			if err := os.Rename(filepath.Join(moved, "old"), filepath.Join(moved, "new")); err != nil {
				t.Fatal(err)
			}
			left, right := a, b
			if test.reverse {
				left, right = b, a
			}
			if code, out := runSync(t, left, right, state, flags); code != 0 {
				t.Fatal(code, out)
			}
			if after := nativeInode(t, filepath.Join(b, final)); after != before {
				t.Fatalf("inode %d became %d", before, after)
			}
			if _, err := os.Stat(filepath.Join(b, absent)); !os.IsNotExist(err) {
				t.Fatalf("old move path remains: %v", err)
			}
			if code, out := runSync(t, left, right, state, flags); code != 0 || !strings.Contains(out, "0 items will be synced") {
				t.Fatal(code, out)
			}
		})
	}
}

func TestNativeDirectoryMoveRetainsChildPropertyHistory(t *testing.T) {
	a, b, state := setup(t)
	writeFile(t, filepath.Join(a, "old/f"), "original")
	flags := map[string]string{"movesexperimental": "true", "confirmbigdel": "false"}
	if code, out := runSync(t, a, b, state, flags); code != 0 {
		t.Fatal(code, out)
	}
	before := nativeInode(t, filepath.Join(b, "old"))
	if err := os.Chmod(filepath.Join(a, "old/f"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(a, "old"), filepath.Join(a, "new")); err != nil {
		t.Fatal(err)
	}
	if code, out := runSync(t, a, b, state, flags); code != 0 {
		t.Fatal(code, out)
	}
	if nativeInode(t, filepath.Join(b, "new")) != before {
		t.Fatal("directory was copied instead of renamed")
	}
	info, err := os.Stat(filepath.Join(b, "new/f"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("child properties propagated during rename: %o", info.Mode().Perm())
	}
	if code, out := runSync(t, a, b, state, flags); code != 0 {
		t.Fatal(code, out)
	}
	info, err = os.Stat(filepath.Join(b, "new/f"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("pending child property history was lost: %v %v", info, err)
	}
}
