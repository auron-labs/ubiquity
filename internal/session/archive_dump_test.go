package session

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/replica"
)

func runDump(t *testing.T, a, b, dir string) (int, string, [2]string) {
	t.Helper()
	s, err := Load(context.Background(), dir, []string{a, b}, prefs.CliOverrides{"batch": {"true"}})
	if err != nil {
		t.Fatal(err)
	}
	s.DumpArchives = true
	var out bytes.Buffer
	code := Run(context.Background(), s, &out, &out)
	return code, out.String(), [2]string{replica.ArchiveRootName(s.Prof.ClientHostName, a), replica.ArchiveRootName(s.Prof.ClientHostName, b)}
}

func TestArchiveDumpsPrecedeScanning(t *testing.T) {
	a, b, dir := setup(t)
	writeFile(t, filepath.Join(a, "f"), "original")
	if code, out := runSync(t, a, b, dir, nil); code != 0 {
		t.Fatal(code, out)
	}
	writeFile(t, filepath.Join(a, "f"), "replacement")
	code, out, names := runDump(t, a, b, dir)
	if code != 0 {
		t.Fatal(code, out)
	}
	old := sha256.Sum256([]byte("original"))
	for _, name := range names {
		_, hash := archiveNameRecord(name, names)
		path := filepath.Join(dir, "ar"+hash+".unison.dump")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var dump struct {
			Root string             `json:"root"`
			Rows []archiveDumpEntry `json:"entries"`
		}
		if err := json.Unmarshal(data, &dump); err != nil {
			t.Fatal(err)
		}
		if dump.Root != name {
			t.Fatalf("wrong replica exported: %q", dump.Root)
		}
		found := false
		for _, row := range dump.Rows {
			if row.Path == "f" {
				found = true
				if row.Props.Size != 8 || row.Fingerprint != hex.EncodeToString(old[:]) {
					t.Fatalf("export contains new scan instead of loaded history: %+v", row)
				}
			}
		}
		if !found {
			t.Fatal("export lost archived file")
		}
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("export is not private: %v %v", info, err)
		}
	}
	if got := readFile(t, filepath.Join(b, "f")); got != "replacement" {
		t.Fatalf("dump flag stopped ordinary synchronization: %q", got)
	}
}

func TestArchiveDumpFailurePreventsPropagation(t *testing.T) {
	a, b, dir := setup(t)
	writeFile(t, filepath.Join(a, "f"), "original")
	if code, out := runSync(t, a, b, dir, nil); code != 0 {
		t.Fatal(code, out)
	}
	names := [2]string{replica.ArchiveRootName(core.CanonicalHostName(), a), replica.ArchiveRootName(core.CanonicalHostName(), b)}
	_, hash := archiveNameRecord(names[0], names)
	if err := os.Mkdir(filepath.Join(dir, "ar"+hash+".unison.dump"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(a, "f"), "replacement")
	if code, out, _ := runDump(t, a, b, dir); code != 3 {
		t.Fatalf("failed export did not stop synchronization: %d %s", code, out)
	}
	if got := readFile(t, filepath.Join(b, "f")); got != "original" {
		t.Fatalf("dump failure replaced destination: %q", got)
	}
}

func TestArchiveDumpPreservesNonUTF8Metadata(t *testing.T) {
	a, b, dir := setup(t)
	bad := string([]byte{'f', 0xff})
	writeFile(t, filepath.Join(a, bad), "bytes")
	if err := os.Symlink(bad, filepath.Join(a, "link")); err != nil {
		t.Fatal(err)
	}
	if code, out := runSync(t, a, b, dir, nil); code != 0 {
		t.Fatal(code, out)
	}
	code, out, names := runDump(t, a, b, dir)
	if code != 0 {
		t.Fatal(code, out)
	}
	_, hash := archiveNameRecord(names[0], names)
	data, err := os.ReadFile(filepath.Join(dir, "ar"+hash+".unison.dump"))
	if err != nil {
		t.Fatal(err)
	}
	var dump struct {
		Entries []archiveDumpEntry `json:"entries"`
	}
	if err := json.Unmarshal(data, &dump); err != nil {
		t.Fatal(err)
	}
	path, link := false, false
	for _, entry := range dump.Entries {
		path = path || string(entry.PathBytes) == bad
		link = link || string(entry.LinkBytes) == bad
	}
	if !path || !link {
		t.Fatalf("raw metadata lost: path=%t link=%t", path, link)
	}
}
