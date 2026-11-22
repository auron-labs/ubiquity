package replica_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/session"
)

// This exercises the actual client and -server wire protocol over process
// pipes. Authentication/OpenSSH integration remains a separate service test.
func TestStdioRemoteProtocol(t *testing.T) {
	base := t.TempDir()
	a, b, st := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
	for _, p := range []string{a, b, st} {
		if err := os.MkdirAll(p, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(base, "unison")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/unison")
	cmd.Dir = filepath.Join(wd, "../..")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	transport := filepath.Join(base, "stdio-transport")
	script := "#!/bin/sh\nexec '" + strings.ReplaceAll(bin, "'", `'\''`) + "' -server\n"
	if err := os.WriteFile(transport, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(a, "big"), strings.Repeat("0123456789abcdef", 40000))
	writeFile(t, filepath.Join(a, "d/child"), "nested")
	writeFile(t, filepath.Join(a, "link"), "base")
	writeFile(t, filepath.Join(b, "target"), "base")
	if err := os.Symlink("target", filepath.Join(b, "link")); err != nil {
		t.Fatal(err)
	}
	remote := "ssh://stdio.invalid" + b
	run := func() {
		t.Helper()
		s, err := session.Load(context.Background(), st, []string{a, remote}, prefs.CliOverrides{"batch": {"true"}, "sshcmd": {transport}, "servercmd": {bin}, "follow": {"Name link"}, "ignore": {"Path target"}})
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if code := session.Run(context.Background(), s, &out, &out); code != 0 {
			t.Fatalf("sync %d: %s", code, &out)
		}
	}
	run()
	if got := readFile(t, filepath.Join(b, "big")); len(got) != 640000 {
		t.Fatal("chunked push failed")
	}
	if readFile(t, filepath.Join(b, "d/child")) != "nested" {
		t.Fatal("directory push failed")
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
	run()
	if readFile(t, filepath.Join(a, "big")) != "reverse data" {
		t.Fatal("chunked pull failed")
	}
	root, err := replica.ParseRoot(remote)
	if err != nil {
		t.Fatal(err)
	}
	target, err := replica.Open(context.Background(), root, replica.SSHOptions{SSHCmd: transport, ServerCmd: bin})
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	if _, err := target.ReadFile(target.Abs("missing")); !os.IsNotExist(err) {
		t.Fatalf("remote ENOENT not recognized: %v", err)
	}
}
