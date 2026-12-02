package session

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/shell"
	"github.com/aaronflorey/unison-rs/internal/terminal"
	"github.com/aaronflorey/unison-rs/internal/trace"
)

func TestMergeCommands(t *testing.T) {
	for _, tc := range []struct {
		name, command, left, right string
		failed                     bool
	}{
		{"new", "printf merged > NEW", "merged", "merged", false},
		{"equal-outputs-nonzero", "printf merged > NEW1; printf merged > NEW2; exit 9", "merged", "merged", false},
		{"unequal-outputs-zero", "printf first > NEW1; printf second > NEW2", "first", "first", false},
		{"unequal-outputs-nonzero", "printf first > NEW1; printf second > NEW2; exit 9", "first", "second", false},
		{"first-input-nonzero", "printf merged > CURRENT1; exit 9", "merged", "merged", false},
		{"second-input", "printf merged > CURRENT2", "merged", "merged", false},
		{"both-inputs-zero", "printf first > CURRENT1; printf second > CURRENT2", "second", "second", false},
		{"equal-inputs-nonzero", "printf merged > CURRENT1; printf merged > CURRENT2; exit 9", "merged", "merged", false},
		{"remaining-input", "rm CURRENT2", "left changed", "left changed", false},
		{"unchanged", "true", "left changed", "right changed differently", true},
		{"both-inputs-nonzero", "printf first > CURRENT1; printf second > CURRENT2; exit 9", "left changed", "right changed differently", true},
		{"failed-new", "printf merged > NEW; exit 9", "left changed", "right changed differently", true},
		{"deleted-inputs", "rm CURRENT1 CURRENT2", "left changed", "right changed differently", true},
		{"missing-archive", "cat CURRENTARCH > NEW", "left changed", "right changed differently", true},
		{"optional-archive", "printf merged CURRENTARCHOPT > NEW", "merged", "merged", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b, st := setup(t)
			writeFile(t, filepath.Join(a, "f"), "base")
			if code, out := runSync(t, a, b, st, nil); code != core.ExitPerfect {
				t.Fatalf("initial sync: %d %s", code, out)
			}
			writeFile(t, filepath.Join(a, "f"), "left changed")
			writeFile(t, filepath.Join(b, "f"), "right changed differently")
			code, out := runSync(t, a, b, st, map[string]string{"merge": "Name f -> " + tc.command, "fastcheck": "false"})
			wantCode := core.ExitPerfect
			if tc.failed {
				wantCode = core.ExitFailed
			}
			if code != wantCode {
				t.Fatalf("exit %d want %d: %s", code, wantCode, out)
			}
			for root, want := range map[string]string{a: tc.left, b: tc.right} {
				if got := readFile(t, filepath.Join(root, "f")); got != want {
					t.Errorf("%s = %q want %q", root, got, want)
				}
				leftovers, err := filepath.Glob(filepath.Join(root, ".unison.merge*"))
				if err != nil || len(leftovers) > 0 {
					t.Errorf("temporary merge files: %v, %v", leftovers, err)
				}
			}
			code, out = runSync(t, a, b, st, map[string]string{"fastcheck": "false"})
			if tc.left == tc.right {
				if code != core.ExitPerfect || !strings.Contains(out, "0 items will be synced") {
					t.Errorf("merged archive did not survive restart: %d %s", code, out)
				}
			} else if code != core.ExitSkippy {
				t.Errorf("conflicting versions incorrectly archived: %d %s", code, out)
			}
		})
	}
}

func TestMergeArchiveAndBackups(t *testing.T) {
	a, b, st := setup(t)
	t.Setenv("UNISONBACKUPDIR", filepath.Join(st, "backup"))
	options := map[string]string{"backupcurr": "Name f", "backup": "Name f", "fastcheck": "false", "maxbackups": "7"}
	writeFile(t, filepath.Join(a, "f"), "base")
	if code, out := runSync(t, a, b, st, options); code != core.ExitPerfect {
		t.Fatalf("initial: %d %s", code, out)
	}
	writeFile(t, filepath.Join(a, "f"), "left changed")
	writeFile(t, filepath.Join(b, "f"), "right changed differently")
	options["merge"] = "Name f -> cat CURRENTARCH > NEW; printf corrupt > CURRENTARCH"
	if code, out := runSync(t, a, b, st, options); code != core.ExitPerfect {
		t.Fatalf("merge: %d %s", code, out)
	}
	for _, root := range []string{a, b} {
		if got := readFile(t, filepath.Join(root, "f")); got != "base" {
			t.Errorf("merged result = %q", got)
		}
	}
	contents := map[string]bool{}
	err := filepath.WalkDir(filepath.Join(st, "backup"), func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			contents[readFile(t, path)] = true
		}
		return nil
	})
	if err != nil || !contents["base"] || !contents["left changed"] || !contents["right changed differently"] || !contents["corrupt"] {
		t.Fatalf("backups corrupted or missing: %v, %v", contents, err)
	}
}

func TestMergeQuotedPathsAndRetainedTemps(t *testing.T) {
	a, b, st := setup(t)
	quoted := a + " root's name"
	if err := os.Rename(a, quoted); err != nil {
		t.Fatal(err)
	}
	a = quoted
	writeFile(t, filepath.Join(a, "f"), "left")
	writeFile(t, filepath.Join(b, "f"), "right")
	code, out := runSync(t, a, b, st, map[string]string{
		"merge": "Name f -> cat CURRENT1 CURRENT2 > NEW", "keeptempfilesaftermerge": "true",
	})
	if code != core.ExitPerfect {
		t.Fatalf("merge: %d %s", code, out)
	}
	for _, root := range []string{a, b} {
		if got := readFile(t, filepath.Join(root, "f")); got != "leftright" {
			t.Errorf("merged result = %q", got)
		}
	}
	leftovers, _ := filepath.Glob(filepath.Join(a, ".unison.merge*"))
	if len(leftovers) != 4 {
		t.Fatalf("retained merge files missing: %v", leftovers)
	}
	if code, out := runSync(t, a, b, st, nil); code != core.ExitPerfect {
		t.Fatalf("restart with retained merge files: %d %s", code, out)
	}
	for _, path := range leftovers {
		if got := readFile(t, filepath.Join(b, filepath.Base(path))); got != "leftright" {
			t.Errorf("retained diagnostic contents = %q", got)
		}
	}
}

func TestMergeRejectsConcurrentEditsAndCancellation(t *testing.T) {
	for _, mode := range []string{"concurrent", "reject", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			a, b, st := setup(t)
			writeFile(t, filepath.Join(a, "f"), "base")
			if code, out := runSync(t, a, b, st, nil); code != 0 {
				t.Fatalf("seed %d: %s", code, out)
			}
			writeFile(t, filepath.Join(a, "f"), "left changed")
			writeFile(t, filepath.Join(b, "f"), "right changed differently")
			command := "printf merged > NEW"
			extra := map[string]string{}
			wantRight := "right changed differently"
			ctx := context.Background()
			switch mode {
			case "concurrent":
				wantRight = "concurrent edit"
				command += "; printf 'concurrent edit' > " + shell.Quote(filepath.Join(b, "f"))
			case "reject":
				extra["batch"], extra["confirmmerge"] = "false", "true"
			default:
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 100*time.Millisecond)
				defer cancel()
				command = "sleep 30; " + command
			}
			extra["merge"] = "Name f -> " + command
			run, items := prepareRun(t, a, b, st, extra)
			run.ui = terminal.NewInput(strings.NewReader("n\n"))
			run.ui.Open(ctx, io.Discard, false)
			it := items[0]
			it.Direction = core.MergeDir
			res := run.propagateItem(ctx, it)
			if res.Err == nil || res.OK {
				t.Fatalf("unsafe merge succeeded: %+v", res)
			}
			if got := readFile(t, filepath.Join(a, "f")); got != "left changed" {
				t.Errorf("left original lost: %q", got)
			}
			if got := readFile(t, filepath.Join(b, "f")); got != wantRight {
				t.Errorf("right original lost: %q", got)
			}
			for side := 1; side <= 2; side++ {
				entries, err := run.arch.Load(side)
				if err != nil || entries["f"].Desc.Size != 4 {
					t.Fatalf("failed merge changed archive: %v, %v", entries, err)
				}
			}
			leftovers, _ := filepath.Glob(filepath.Join(a, ".unison.merge*"))
			if len(leftovers) > 0 {
				t.Errorf("temporary merge files remain: %v", leftovers)
			}
		})
	}
}

type mergeFailBackup struct{ *replica.Local }

func (*mergeFailBackup) Backup(string, string, string, replica.BackupOptions) error {
	return errors.New("backup unavailable")
}

func TestMergeArchivesOnlySuccessfulReplacement(t *testing.T) {
	a, b, st := setup(t)
	writeFile(t, filepath.Join(a, "f"), "base")
	if code, out := runSync(t, a, b, st, nil); code != 0 {
		t.Fatalf("seed %d: %s", code, out)
	}
	writeFile(t, filepath.Join(a, "f"), "left changed")
	writeFile(t, filepath.Join(b, "f"), "right changed differently")
	run, items := prepareRun(t, a, b, st, map[string]string{"merge": "Name f -> printf merged > NEW", "backup": "Name f"})
	run.targets[1] = &mergeFailBackup{run.targets[1].(*replica.Local)}
	it := items[0]
	it.Direction = core.MergeDir
	res := run.propagateItem(context.Background(), it)
	if res.OK || res.Err == nil {
		t.Fatalf("second backup failure ignored: %+v", res)
	}
	if got := readFile(t, filepath.Join(a, "f")); got != "merged" {
		t.Fatalf("first replacement = %q", got)
	}
	if got := readFile(t, filepath.Join(b, "f")); got != "right changed differently" {
		t.Fatalf("second original lost: %q", got)
	}
	first, _ := run.arch.Load(1)
	second, _ := run.arch.Load(2)
	if first["f"].Desc.Size != 6 || second["f"].Desc.Size != 4 {
		t.Fatalf("archives not tied to successful operations: %+v %+v", first["f"], second["f"])
	}
}

func TestMergeLogReportsOCamlSignalNumber(t *testing.T) {
	a, b, st := setup(t)
	writeFile(t, filepath.Join(a, "f"), "base")
	if code, out := runSync(t, a, b, st, nil); code != core.ExitPerfect {
		t.Fatalf("initial sync: %d %s", code, out)
	}
	writeFile(t, filepath.Join(a, "f"), "left")
	writeFile(t, filepath.Join(b, "f"), "right")
	logger := trace.New(st, io.Discard)
	defer logger.Close()
	ctx := trace.WithLogger(context.Background(), logger)
	logfile := filepath.Join(st, "merge.log")
	ov := prefs.CliOverrides{"batch": {"true"}, "fastcheck": {"false"}, "logfile": {logfile}, "merge": {"Name f -> kill -KILL $$"}}
	s, err := Load(ctx, st, []string{a, b}, ov)
	if err != nil {
		t.Fatal(err)
	}
	Run(ctx, s, io.Discard, io.Discard)
	// files.ml showStatus prints OCaml's portable number: SIGKILL is -7.
	if got := readFile(t, logfile); !strings.Contains(got, "Merge result (killed with signal -7)") {
		t.Errorf("merge log:\n%s", got)
	}
}
