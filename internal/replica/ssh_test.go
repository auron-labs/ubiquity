package replica_test

import (
	"bytes"
	"context"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/session"
)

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

// Both transports run this test binary as the server (see TestMain); the
// stdio one stands in for ssh with a script, the OpenSSH one needs
// passwordless `ssh localhost`.
func TestRemoteSync(t *testing.T) {
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	stdio := filepath.Join(t.TempDir(), "stdio-transport")
	if err := os.WriteFile(stdio, []byte("#!/bin/sh\nshift 3\nexec \"$@\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, transport := range []struct {
		name, host string
		prefs      prefs.CliOverrides
	}{
		{"stdio", "stdio.invalid", prefs.CliOverrides{"sshcmd": {stdio}, "servercmd": {bin}}},
		{"openssh", "localhost", prefs.CliOverrides{"sshargs": {"-o BatchMode=yes"}, "servercmd": {bin}}},
	} {
		t.Run(transport.name, func(t *testing.T) {
			if transport.name == "openssh" && exec.Command("ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", "localhost", "true").Run() != nil {
				t.Skip("ssh -o BatchMode=yes localhost unavailable")
			}
			base := t.TempDir()
			a, b, st := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
			if err := os.MkdirAll(st, 0o700); err != nil {
				t.Fatal(err)
			}
			run := func() string {
				t.Helper()
				ov := prefs.CliOverrides{"batch": {"true"}, "follow": {"Name link"}, "ignore": {"Path target"}}
				maps.Copy(ov, transport.prefs)
				s, err := session.Load(context.Background(), st, []string{a, "ssh://" + transport.host + "/" + b}, ov)
				if err != nil {
					t.Fatal(err)
				}
				var out bytes.Buffer
				if code := session.Run(context.Background(), s, &out, &out); code != 0 {
					t.Fatalf("sync %d: %s", code, &out)
				}
				return out.String()
			}
			big := strings.Repeat("0123456789abcdef", 40000) // several wire frames
			writeFile(t, filepath.Join(a, "big"), big)
			writeFile(t, filepath.Join(a, "d/child"), "nested")
			writeFile(t, filepath.Join(a, "link"), "base")
			if err := os.Symlink("big", filepath.Join(a, "lnk")); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(b, "target"), "base")
			if err := os.Symlink("target", filepath.Join(b, "link")); err != nil {
				t.Fatal(err)
			}
			run()
			if readFile(t, filepath.Join(b, "big")) != big || readFile(t, filepath.Join(b, "d/child")) != "nested" {
				t.Fatal("push failed")
			}
			if got, err := os.Readlink(filepath.Join(b, "lnk")); err != nil || got != "big" {
				t.Fatalf("lnk -> %q (%v)", got, err)
			}
			if out := run(); !strings.Contains(out, "Nothing to do: replicas have not changed since last sync.") {
				t.Fatalf("repeat run was not a no-op:\n%s", out)
			}

			writeFile(t, filepath.Join(a, "link"), "new target content")
			run()
			if readFile(t, filepath.Join(b, "target")) != "new target content" {
				t.Fatal("remote followed-target update failed")
			}
			if link, err := os.Readlink(filepath.Join(b, "link")); err != nil || link != "target" {
				t.Fatal("remote symlink replaced", link, err)
			}

			writeFile(t, filepath.Join(b, "big"), "reverse data")
			writeFile(t, filepath.Join(b, "born"), "on b")
			run()
			if readFile(t, filepath.Join(a, "big")) != "reverse data" || readFile(t, filepath.Join(a, "born")) != "on b" {
				t.Fatal("pull failed")
			}
			if err := os.Remove(filepath.Join(b, "born")); err != nil {
				t.Fatal(err)
			}
			run()
			if _, err := os.Stat(filepath.Join(a, "born")); !os.IsNotExist(err) {
				t.Fatal("remote deletion did not propagate")
			}
		})
	}
}

func TestParseRoot(t *testing.T) {
	for _, tc := range []struct{ spec, user, host, port, path, canon string }{
		{"ssh://user@host.example:2222/some/dir", "user", "host.example", "2222", "some/dir", "ssh://user@host.example:2222/some/dir"},
		{"ssh://localhost//tmp/x", "", "localhost", "", "/tmp/x", "ssh://localhost//tmp/x"},
		{"ssh://localhost", "", "localhost", "", "", "ssh://localhost"},
		{"ssh://localhost/", "", "localhost", "", "", "ssh://localhost"},
	} {
		r, err := replica.ParseRoot(tc.spec)
		if err != nil {
			t.Fatalf("ParseRoot(%q): %v", tc.spec, err)
		}
		if r.Kind != replica.SSHKind || r.User != tc.user || r.Host != tc.host || r.Port != tc.port || r.Path != tc.path || r.Canon != tc.canon {
			t.Errorf("ParseRoot(%q) = %+v, want path %q canon %q", tc.spec, r, tc.path, tc.canon)
		}
	}
	if _, err := replica.ParseRoot("socket://localhost/tmp/x"); err == nil {
		t.Fatal("socket:// should be rejected")
	}
	r, err := replica.ParseRoot(filepath.Join(t.TempDir(), "path"))
	if err != nil || r.Kind != replica.LocalKind {
		t.Fatalf("local: %+v %v", r, err)
	}
}
