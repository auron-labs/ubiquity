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

func runDump(t *testing.T, a, b, dir string) (int, string) {
	t.Helper()
	s, err := Load(context.Background(), dir, []string{a, b}, prefs.CliOverrides{"batch": {"true"}})
	if err != nil {
		t.Fatal(err)
	}
	s.DumpArchives = true
	var out bytes.Buffer
	code := Run(context.Background(), s, &out, &out)
	return code, out.String()
}

type archiveDump struct {
	Root    string `json:"root"`
	Entries []struct {
		Path      string `json:"path"`
		PathBytes []byte `json:"pathBytes"`
		Props     struct {
			Size int64 `json:"Size"`
		} `json:"props"`
		Fingerprint string `json:"fingerprint"`
		LinkBytes   []byte `json:"linkBytes"`
	} `json:"entries"`
}

// readDumps decodes every archive dump in dir, keyed by file path.
func readDumps(t *testing.T, dir string) map[string]archiveDump {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "ar*.unison.dump"))
	if err != nil {
		t.Fatal(err)
	}
	dumps := map[string]archiveDump{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var dump archiveDump
		if err := json.Unmarshal(data, &dump); err != nil {
			t.Fatal(err)
		}
		dumps[path] = dump
	}
	return dumps
}

func TestArchiveDumpsPrecedeScanning(t *testing.T) {
	a, b, dir := setup(t)
	writeFile(t, filepath.Join(a, "f"), "original")
	if code, out := runSync(t, a, b, dir, nil); code != 0 {
		t.Fatal(code, out)
	}
	writeFile(t, filepath.Join(a, "f"), "replacement")
	code, out := runDump(t, a, b, dir)
	if code != 0 {
		t.Fatal(code, out)
	}
	old := sha256.Sum256([]byte("original"))
	dumps := readDumps(t, dir)
	roots := map[string]bool{}
	for _, dump := range dumps {
		roots[dump.Root] = true
	}
	host := core.CanonicalHostName()
	if len(dumps) != 2 || !roots[replica.ArchiveRootName(host, a)] || !roots[replica.ArchiveRootName(host, b)] {
		t.Fatalf("exported replicas: %v", roots)
	}
	for path, dump := range dumps {
		found := false
		for _, row := range dump.Entries {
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
	if code, out := runDump(t, a, b, dir); code != 0 {
		t.Fatal(code, out)
	}
	for path := range readDumps(t, dir) {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(a, "f"), "replacement")
	if code, out := runDump(t, a, b, dir); code != 3 {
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
	code, out := runDump(t, a, b, dir)
	if code != 0 {
		t.Fatal(code, out)
	}
	path, link := false, false
	for _, dump := range readDumps(t, dir) {
		for _, entry := range dump.Entries {
			path = path || string(entry.PathBytes) == bad
			link = link || string(entry.LinkBytes) == bad
		}
	}
	if !path || !link {
		t.Fatalf("raw metadata lost: path=%t link=%t", path, link)
	}
}
