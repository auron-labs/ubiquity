package replica_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/session"
)

// sshLocalhost reports whether `ssh -o BatchMode=yes localhost true`
// works; the SSH tests skip otherwise (C-XFER-2 needs a real spawn).
func sshLocalhost() bool {
	cmd := exec.Command("ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", "localhost", "true")
	return cmd.Run() == nil
}

// buildUnison compiles the real binary once per test binary run — the
// spawned remote server must be this program (`-server` mode).
var builtBin string

func unisonBin(t *testing.T) string {
	t.Helper()
	if builtBin != "" {
		return builtBin
	}
	wd, _ := os.Getwd()
	root := filepath.Clean(filepath.Join(wd, "..", ".."))
	out := filepath.Join(t.TempDir(), "unison")
	cmd := exec.Command("go", "build", "-o", out, "./cmd/unison")
	cmd.Dir = root
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build unison binary: %v\n%s", err, o)
	}
	builtBin = out
	return out
}

func writeFile(t *testing.T, p, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return string(b)
}

// runSync runs one batch session: local dir <-> ssh://localhost<dir>.
func runSync(t *testing.T, ra, rb, st string) (int, string) {
	t.Helper()
	bin := unisonBin(t)
	ov := prefs.CliOverrides{
		"batch":     {"true"},
		"servercmd": {bin},
		"sshargs":   {"-o BatchMode=yes"},
	}
	ctx := context.Background()
	s, err := session.Load(ctx, st, []string{ra, "ssh://localhost" + rb}, ov)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var buf bytes.Buffer
	code := session.Run(ctx, s, &buf, &buf)
	return code, buf.String()
}

// End-to-end: file created remotely over real ssh spawn, repeat run is
// a no-op, and a remote-side update propagates back (both directions).
func TestSSHSync(t *testing.T) {
	if !sshLocalhost() {
		t.Skip("ssh -o BatchMode=yes localhost unavailable; skipping SSH e2e")
	}
	base := t.TempDir()
	ra := filepath.Join(base, "a")
	rb := filepath.Join(base, "b")
	st := filepath.Join(base, "state")
	for _, dir := range []string{ra, rb, st} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	writeFile(t, filepath.Join(ra, "f.txt"), "over the wire\n")
	writeFile(t, filepath.Join(ra, "d/deep.txt"), "nested\n")
	if err := os.Symlink("f.txt", filepath.Join(ra, "lnk")); err != nil {
		t.Fatal(err)
	}
	// >256KiB to exercise chunked writeTemp/readFile frames.
	big := strings.Repeat("0123456789abcdef", 40000) // 640KiB
	writeFile(t, filepath.Join(ra, "big.bin"), big)

	code, out := runSync(t, ra, rb, st)
	if code != core.ExitPerfect {
		t.Fatalf("initial sync exit %d\n%s", code, out)
	}
	if got := readFile(t, filepath.Join(rb, "f.txt")); got != "over the wire\n" {
		t.Fatalf("f.txt = %q", got)
	}
	if got := readFile(t, filepath.Join(rb, "d/deep.txt")); got != "nested\n" {
		t.Fatalf("deep.txt = %q", got)
	}
	if got, err := os.Readlink(filepath.Join(rb, "lnk")); err != nil || got != "f.txt" {
		t.Fatalf("lnk -> %q (%v)", got, err)
	}
	if got := readFile(t, filepath.Join(rb, "big.bin")); got != big {
		t.Fatalf("big.bin corrupted (%d bytes)", len(got))
	}

	// Repeat run must be a no-op.
	code, out = runSync(t, ra, rb, st)
	if code != core.ExitPerfect || !strings.Contains(out, "0 items will be synced") {
		t.Fatalf("no-op run: exit %d\n%s", code, out)
	}

	// Reverse: edit + new file on the "remote" side propagates back.
	writeFile(t, filepath.Join(rb, "f.txt"), "v2 remote\n")
	writeFile(t, filepath.Join(rb, "newremote.txt"), "born on b\n")
	code, out = runSync(t, ra, rb, st)
	if code != core.ExitPerfect {
		t.Fatalf("reverse sync exit %d\n%s", code, out)
	}
	if got := readFile(t, filepath.Join(ra, "f.txt")); got != "v2 remote\n" {
		t.Fatalf("pulled f.txt = %q", got)
	}
	if got := readFile(t, filepath.Join(ra, "newremote.txt")); got != "born on b\n" {
		t.Fatalf("pulled newremote.txt = %q", got)
	}

	// Deletion on the remote side propagates back too.
	os.Remove(filepath.Join(rb, "newremote.txt"))
	code, out = runSync(t, ra, rb, st)
	if code != core.ExitPerfect {
		t.Fatalf("delete sync exit %d\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(ra, "newremote.txt")); !os.IsNotExist(err) {
		t.Fatal("delete did not propagate back")
	}
}

// ParseRoot sanity: ssh:// URI structure.
func TestParseRoot(t *testing.T) {
	r, err := replica.ParseRoot("ssh://user@host.example:2222/some/dir")
	if err != nil {
		t.Fatal(err)
	}
	if r.Kind != replica.SSHKind || r.Host != "host.example" || r.User != "user" ||
		r.Port != "2222" || r.Path != "/some/dir" {
		t.Fatalf("parsed: %+v", r)
	}
	if r.Canon != "ssh://user@host.example:2222/some/dir" {
		t.Fatalf("canon %q", r.Canon)
	}
	r, err = replica.ParseRoot("ssh://localhost/tmp/x")
	if err != nil || r.Kind != replica.SSHKind || r.Host != "localhost" || r.Path != "/tmp/x" {
		t.Fatalf("parsed: %+v %v", r, err)
	}
	if _, err := replica.ParseRoot("socket://localhost/tmp/x"); err == nil {
		t.Fatal("socket:// should be rejected")
	}
	r, err = replica.ParseRoot(filepath.Join(t.TempDir(), "path"))
	if err != nil || r.Kind != replica.LocalKind {
		t.Fatalf("local: %+v %v", r, err)
	}
}
