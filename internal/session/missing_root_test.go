package session

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/state"
)

func TestMissingDirectoryRoots(t *testing.T) {
	for _, contents := range []string{"", "file"} {
		t.Run("new-root/"+contents, func(t *testing.T) {
			a, b, dir := setup(t)
			if err := os.Remove(b); err != nil {
				t.Fatal(err)
			}
			if contents != "" {
				writeFile(t, filepath.Join(a, contents), "payload")
			}
			if code, out := runSync(t, a, b, dir, nil); code != 0 {
				t.Fatalf("create missing replica: %d %s", code, out)
			}
			if info, err := os.Stat(b); err != nil || !info.IsDir() {
				t.Fatalf("missing replica was not created: %v %v", info, err)
			}
			if contents != "" && readFile(t, filepath.Join(b, contents)) != "payload" {
				t.Fatal("new replica lost contents")
			}
			if code, out := runSync(t, a, b, dir, nil); code != 0 {
				t.Fatalf("restart after root creation: %d %s", code, out)
			}
		})
	}
	t.Run("both-absent", func(t *testing.T) {
		a, b, dir := setup(t)
		for _, root := range []string{a, b} {
			if err := os.Remove(root); err != nil {
				t.Fatal(err)
			}
		}
		if code, out := runSync(t, a, b, dir, nil); code != 0 {
			t.Fatalf("both roots absent: %d %s", code, out)
		}
		for _, root := range []string{a, b} {
			if _, err := os.Stat(root); !os.IsNotExist(err) {
				t.Fatalf("empty replica was created: %s %v", root, err)
			}
		}
	})
}

func TestEmptyRootHistoryDoesNotTriggerDeletionGuard(t *testing.T) {
	a, b, dir := setup(t)
	if code, out := runSync(t, a, b, dir, nil); code != 0 {
		t.Fatal(code, out)
	}
	writeFile(t, filepath.Join(a, "file"), "payload")
	if code, out := runSync(t, a, b, dir, nil); code != 0 {
		t.Fatalf("unchanged empty destination was treated as emptied: %d %s", code, out)
	}
	if readFile(t, filepath.Join(b, "file")) != "payload" {
		t.Fatal("new file was not propagated")
	}
}

func TestEstablishedDirectoryRootRemoval(t *testing.T) {
	for _, guard := range []string{"true", "false"} {
		t.Run("confirmbigdel="+guard, func(t *testing.T) {
			a, b, dir := setup(t)
			writeFile(t, filepath.Join(a, "file"), "payload")
			if code, out := runSync(t, a, b, dir, nil); code != 0 {
				t.Fatal(code, out)
			}
			if err := os.RemoveAll(a); err != nil {
				t.Fatal(err)
			}
			code, out := runSync(t, a, b, dir, map[string]string{"confirmbigdel": guard})
			if guard == "true" {
				if code != 3 || readFile(t, filepath.Join(b, "file")) != "payload" {
					t.Fatalf("root-loss guard: %d %s", code, out)
				}
			} else {
				if code != 0 {
					t.Fatalf("explicit root deletion: %d %s", code, out)
				}
				if _, err := os.Stat(b); !os.IsNotExist(err) {
					t.Fatalf("surviving root was retained: %v", err)
				}
			}
		})
	}
}

func TestLegacyDirectoryRootRemoval(t *testing.T) {
	a, b, dir := setup(t)
	writeFile(t, filepath.Join(a, "file"), "payload")
	if code, out := runSync(t, a, b, dir, nil); code != 0 {
		t.Fatal(code, out)
	}
	archive, err := state.Open(archivePath(t, dir, a, b), false)
	if err != nil {
		t.Fatal(err)
	}
	err = archive.Tx(context.Background(), func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM entries WHERE path = ''"); err != nil {
			return err
		}
		_, err := tx.Exec("DELETE FROM meta WHERE key = 'directoryRoots'")
		return err
	})
	archive.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(a); err != nil {
		t.Fatal(err)
	}
	if code, out := runSync(t, a, b, dir, map[string]string{"confirmbigdel": "false"}); code != 0 {
		t.Fatal(code, out)
	}
	if _, err := os.Stat(b); !os.IsNotExist(err) {
		t.Fatalf("legacy history recreated a deleted root: %v", err)
	}
}
