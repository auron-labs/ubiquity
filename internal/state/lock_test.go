package state

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestArchiveLockContentionAndOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), "archive.db")
	a, err := Open(path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := Open(path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err := a.Tx(context.Background(), func(tx *sql.Tx) error {
		if err := writeMeta(b, "blocked", "value"); !IsLocked(err) {
			t.Fatalf("concurrent writer was not blocked: %v", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	unlock, err := acquireArchiveLock(path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if _, err := Open(path, false); !IsLocked(err) {
		t.Fatalf("locked archive opened: %v", err)
	}
	ignored, err := Open(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeMeta(ignored, "allowed", "value"); err != nil {
		t.Fatal(err)
	}
	ignored.Close()
	if _, err := os.Stat(path + ".lock"); !os.IsNotExist(err) {
		t.Fatalf("explicit override left the stale lock: %v", err)
	}
	unlock()
	if err := writeMeta(b, "retry", "value"); err != nil {
		t.Fatalf("writer failed after release: %v", err)
	}
}

func TestArchiveLockCleanup(t *testing.T) {
	for _, kind := range []string{"rollback", "invalid-database", "replacement"} {
		t.Run(kind, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "archive.db")
			switch kind {
			case "rollback":
				a, err := Open(path, false)
				if err != nil {
					t.Fatal(err)
				}
				defer a.Close()
				failure := errors.New("abort transaction")
				if err := a.Tx(context.Background(), func(*sql.Tx) error { return failure }); !errors.Is(err, failure) {
					t.Fatal(err)
				}
			case "invalid-database":
				if err := os.WriteFile(path, []byte("invalid database"), 0o600); err != nil {
					t.Fatal(err)
				}
				if _, err := Open(path, false); err == nil {
					t.Fatal("invalid database accepted")
				}
			case "replacement":
				unlock, err := acquireArchiveLock(path, false)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(path + ".lock"); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path+".lock", []byte("replacement"), 0o600); err != nil {
					t.Fatal(err)
				}
				unlock()
				data, err := os.ReadFile(path + ".lock")
				if err != nil || string(data) != "replacement" {
					t.Fatalf("replacement lock removed: %q %v", data, err)
				}
				return
			}
			if _, err := os.Stat(path + ".lock"); !os.IsNotExist(err) {
				t.Fatalf("lock leaked: %v", err)
			}
			left, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".archive-lock-*"))
			if err != nil || len(left) != 0 {
				t.Fatalf("temporary locks leaked: %v %v", left, err)
			}
		})
	}
}

func TestArchiveLockSharedByLegacySymlink(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	a, err := Open(path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	alias := filepath.Join(filepath.Dir(path), "canonical.db")
	if err := os.Symlink(filepath.Base(path), alias); err != nil {
		t.Fatal(err)
	}
	b, err := Open(alias, false)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err := a.Tx(context.Background(), func(*sql.Tx) error {
		if err := writeMeta(b, "blocked", "value"); !IsLocked(err) {
			t.Fatalf("alias bypassed checkpoint lock: %v", err)
		}
		if _, err := Open(alias, false); !IsLocked(err) {
			t.Fatalf("alias bypassed startup lock: %v", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := writeMeta(b, "released", "value"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(alias + ".lock"); !os.IsNotExist(err) {
		t.Fatalf("alias created a second lock: %v", err)
	}
}
