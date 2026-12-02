package parity

import (
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestMoveAuditCountsOnlyNewOperations(t *testing.T) {
	state := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(state, "db"), 0o700))
	db, err := sql.Open("sqlite", filepath.Join(state, "db", "ar-test.db"))
	must(t, err)
	defer db.Close()
	_, err = db.Exec("CREATE TABLE ops(id INTEGER PRIMARY KEY,action TEXT,status TEXT); INSERT INTO ops VALUES(1,'move','ok')")
	must(t, err)
	check := captureMoveAudit(t, new(0), state, false)
	_, err = db.Exec("INSERT INTO ops VALUES(2,'copy','ok')")
	must(t, err)
	check()
	check = captureMoveAudit(t, new(1), state, false)
	_, err = db.Exec("INSERT INTO ops VALUES(3,'move','ok'); INSERT INTO ops VALUES(4,'move','failed')")
	must(t, err)
	check()
	log := filepath.Join(state, "move-audit.log")
	must(t, os.WriteFile(log, []byte("[END] Moving/renaming file old\n"), 0o600))
	check = captureMoveAudit(t, new(1), state, true)
	f, err := os.OpenFile(log, os.O_APPEND|os.O_WRONLY, 0o600)
	must(t, err)
	_, err = f.WriteString("[END] Copying file copied\n[END] Moving/renaming file new\n")
	must(t, err)
	must(t, f.Close())
	check()
}

func TestFilePatternCheck(t *testing.T) {
	root := t.TempDir()
	must(t, os.WriteFile(filepath.Join(root, "command"), []byte("remote-server-2.53\n"), 0o600))
	checkFiles(t, []FileCheck{{Side: 1, Path: "command", Kind: "match", Data: `^remote-server-[0-9]+\.[0-9]+\n$`}}, root, root, root)
}

func TestBackupEnvironmentDoesNotMaskDirectoryOption(t *testing.T) {
	t.Setenv("UNISONBACKUPDIR", "/must-not-use")
	state := t.TempDir()
	for _, flags := range [][]string{nil, {"-backupdir", "/explicit"}, {"-backupdir=/explicit"}} {
		got := ""
		for _, value := range runEnvironment(state, flags) {
			if after, ok := strings.CutPrefix(value, "UNISONBACKUPDIR="); ok {
				got = after
			}
		}
		want := ""
		if flags == nil {
			want = filepath.Join(state, "backup")
		}
		if got != want {
			t.Errorf("flags=%v backup environment=%q want=%q", flags, got, want)
		}
	}
}

// §7 sensitivity: the comparator must catch a single changed byte in
// synced content and a single changed decision arrow. These exercise
// snapshot() and decisions() directly — if they ever degenerate (e.g.
// hashing by length), these fail.
func TestComparatorSensitivity(t *testing.T) {
	a := t.TempDir()
	b := t.TempDir()
	must(t, os.WriteFile(filepath.Join(a, "f"), []byte("abc\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(b, "f"), []byte("abc\n"), 0o644))
	if len(snapshot(t, a, nil)) != len(snapshot(t, b, nil)) {
		t.Fatal("identical trees must compare equal")
	}
	for k := range snapshot(t, a, nil) {
		if snapshot(t, a, nil)[k] != snapshot(t, b, nil)[k] {
			t.Fatalf("identical trees differ at %s", k)
		}
	}
	// one byte changed
	must(t, os.WriteFile(filepath.Join(b, "f"), []byte("abd\n"), 0o644))
	if snapshot(t, a, nil)["f"] == snapshot(t, b, nil)["f"] {
		t.Fatal("comparator missed a one-byte content change")
	}
	// one mode bit changed
	must(t, os.WriteFile(filepath.Join(b, "f"), []byte("abc\n"), 0o644))
	must(t, os.Chmod(filepath.Join(b, "f"), 0o640))
	if snapshot(t, a, nil)["f"] == snapshot(t, b, nil)["f"] {
		t.Fatal("comparator missed a permission change")
	}
}

func TestDecisionExtractionIgnoresTraceMessages(t *testing.T) {
	var output strings.Builder
	for _, prefix := range []string{"[copy]", "[12:34:56: copy]", "[server: copy]", "[12:34:56: server: copy]", "[BGN]"} {
		output.WriteString(prefix + " copyRegFile(/a,f) -> (/b,f,modified on 2026-10-27 at  1:47:37  size 8         rw-r--r--)\n")
	}
	// Bracketed filenames in real status/arrow/path columns remain decisions.
	output.WriteString("file ---->            [copy] payload\nchanged <-?-> changed    [BGN] payload\n")
	want := "----> [copy] payload|<-?-> [BGN] payload"
	if got := strings.Join(decisions(output.String()), "|"); got != want {
		t.Fatalf("decisions=%q want=%q", got, want)
	}
}

func TestDecisionExtraction(t *testing.T) {
	fixture := loadNormalizationFixture(t)
	if got := decisions(fixture.Output); !slices.Equal(got, fixture.Decisions) {
		t.Fatalf("fixture decisions=%q want=%q", got, fixture.Decisions)
	}
	ref := "changed  ----> file      f  \n  a            : changed file\nnew dir  <----            d\n"
	got := decisions(ref)
	want := []string{"----> f", "<---- d"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("decisions=%v want %v", got, want)
	}
	// A decision needs the text UI's status/path column separator.
	ref2 := "changed  <-?-> changed    g\nPropagating updates\n----> not-a-decision\n"
	got = decisions(ref2)
	if len(got) != 1 || got[0] != "<-?-> g" {
		t.Fatalf("decisions=%v", got)
	}
	ref = "new file ---->            a name with spaces\nchanged <==== changed    nested/two  spaces\n"
	port := "new file ---->            a name with spaces\nchanged <----            nested/two  spaces\n"
	want = []string{"----> a name with spaces", "<---- nested/two  spaces"}
	for _, output := range []string{ref, port} {
		if got := decisions(output); strings.Join(got, "|") != strings.Join(want, "|") {
			t.Fatalf("decisions=%q want=%q", got, want)
		}
	}
	colored := "\x1b[32mchanged\x1b[0m \x1b[1;32m====>\x1b[0m            f\n"
	if got := decisions(colored); len(got) != 1 || got[0] != "----> f" {
		t.Fatalf("colored decisions=%q", got)
	}
	if strings.Join(decisions("changed ---->            f\n"), "|") == strings.Join(decisions("changed <----            f\n"), "|") {
		t.Fatal("comparator missed a changed decision arrow")
	}
	ordered := "changed ---->            z\nchanged ---->            a\n"
	if got := strings.Join(decisionLines(ordered), "|"); got != "----> z|----> a" {
		t.Fatalf("decision order lost: %q", got)
	}
	if got := strings.Join(decisions(ordered), "|"); got != "----> a|----> z" {
		t.Fatalf("unordered comparison changed: %q", got)
	}
}

func TestSnapshotMetadataSensitivity(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "f")
	must(t, os.WriteFile(p, []byte("same"), 0o644))
	stamp := time.Unix(1700000000, 0)
	must(t, os.Chtimes(p, stamp, stamp))
	before := snapshot(t, root, map[string]bool{"f": true})["f"]
	must(t, os.Chtimes(p, stamp.Add(time.Millisecond), stamp.Add(time.Millisecond)))
	if before == snapshot(t, root, map[string]bool{"f": true})["f"] {
		t.Fatal("comparator missed a subsecond timestamp change")
	}
	for _, bit := range []os.FileMode{os.ModeSetuid, os.ModeSetgid, os.ModeSticky} {
		if snapshotMode(0o644) == snapshotMode(0o644|bit) {
			t.Fatalf("comparator missed special mode bit %v", bit)
		}
	}
	must(t, os.Mkdir(filepath.Join(root, "directory"), 0o755))
	before = snapshot(t, root, nil)["directory"]
	must(t, os.Chmod(filepath.Join(root, "directory"), 0o755|os.ModeSticky))
	if before == snapshot(t, root, nil)["directory"] {
		t.Fatal("snapshot missed a directory's sticky bit")
	}
	must(t, os.Symlink("f", filepath.Join(root, "link")))
	before = snapshot(t, root, nil)["link"]
	must(t, os.Remove(filepath.Join(root, "link")))
	must(t, os.Symlink("other", filepath.Join(root, "link")))
	if before == snapshot(t, root, nil)["link"] {
		t.Fatal("comparator missed a symlink target change")
	}
}

func TestMoveFixtureAndIdentity(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	applyOp(t, b, FileOp{Op: "write", Path: "old", Data: "unchanged"})
	check := captureMoves(t, []MoveCheck{{Side: 2, From: "old", To: "nested/new"}}, a, b)
	applyOp(t, b, FileOp{Op: "rename", Path: "old", Data: "nested/new"})
	check()
	checkFiles(t, []FileCheck{{Side: 2, Path: "old", Kind: "absent"}, {Side: 2, Path: "nested", Kind: "directory"}, {Side: 2, Path: "nested/new", Kind: "file", Data: "unchanged"}}, a, b, t.TempDir())
}
