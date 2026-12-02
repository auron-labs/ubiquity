package session

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/prefs"
)

func TestConnectionOnlyPreservesFilesAndHistory(t *testing.T) {
	for _, existing := range []bool{false, true} {
		name := "without-archive"
		if existing {
			name = "with-archive"
		}
		t.Run(name, func(t *testing.T) {
			a, b, st := setup(t)
			writeFile(t, filepath.Join(a, "f"), "original")
			writeFile(t, filepath.Join(a, "keep"), "keep")
			var before []byte
			var archive string
			if existing {
				if code, out := runSync(t, a, b, st, nil); code != 0 {
					t.Fatal(code, out)
				}
				archive = archivePath(t, st, a, b)
				var err error
				before, err = os.ReadFile(archive)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(filepath.Join(a, "f")); err != nil {
					t.Fatal(err)
				}
			}
			s, err := Load(context.Background(), st, []string{a, b}, prefs.CliOverrides{"batch": {"true"}, "mountpoint": {"missing"}})
			if err != nil {
				t.Fatal(err)
			}
			s.TestServer = true
			var out bytes.Buffer
			if code := Run(context.Background(), s, &out, &out); code != 0 {
				t.Fatal(code, out.String())
			}
			if strings.Contains(out.String(), "Reconciling") || strings.Contains(out.String(), "No archive") {
				t.Fatalf("connection-only entered synchronization: %s", &out)
			}
			if existing {
				after, err := os.ReadFile(archive)
				if err != nil || !bytes.Equal(before, after) {
					t.Fatalf("connection-only changed history: %v", err)
				}
				if got := readFile(t, filepath.Join(b, "f")); got != "original" {
					t.Fatalf("connection-only propagated deletion: %q", got)
				}
			} else {
				if _, err := os.Stat(filepath.Join(b, "f")); !os.IsNotExist(err) {
					t.Fatalf("connection-only copied source: %v", err)
				}
				if _, err := os.Stat(filepath.Join(st, "db")); !os.IsNotExist(err) {
					t.Fatalf("connection-only created history: %v", err)
				}
			}
		})
	}
}
