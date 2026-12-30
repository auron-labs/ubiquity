package parity

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/shell"
)

// standInSSH writes an ssh replacement that records its arguments, drops
// `host -e none` and hands the rest to a shell on this machine, as sshd would.
// The server gets home as its home directory and the directories in path
// first on its PATH, so these tests need no SSH service and never touch the
// real home directory.
func standInSSH(t *testing.T, st, home string, path ...string) string {
	t.Helper()
	remoteState := filepath.Join(st, "remote-state")
	must(t, os.MkdirAll(remoteState, 0o700))
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$0.args\"\nshift 3\n" +
		"export HOME=" + shell.Quote(home) + " UNISON=" + shell.Quote(remoteState) +
		" PATH=" + shell.Quote(strings.Join(append(path, os.Getenv("PATH")), ":")) + "\nexec sh -c \"$*\"\n"
	standIn := filepath.Join(st, "ssh-stand-in")
	must(t, os.WriteFile(standIn, []byte(script), 0o700))
	return standIn
}

func TestSSHRootPaths(t *testing.T) {
	for _, tc := range []struct {
		name string
		// root follows ssh://fixture; @ELSEWHERE is a directory outside home.
		root string
		// want is the synchronized directory, relative to the fixture base.
		want string
	}{
		{"single slash is relative to the home directory", "/docs/b", "home/docs/b"},
		{"double slash is absolute", "/@ELSEWHERE", "elsewhere"},
		{"host alone is the home directory", "", "home"},
		{"trailing slash is the home directory", "/", "home"},
	} {
		for _, e := range engines(t) {
			t.Run(tc.name+"/"+e.name, func(t *testing.T) {
				base := t.TempDir()
				a, st, home := filepath.Join(base, "a"), filepath.Join(base, "state"), filepath.Join(base, "home")
				want := filepath.Join(base, tc.want)
				for _, dir := range []string{a, st, home, want, filepath.Join(base, "elsewhere")} {
					must(t, os.MkdirAll(dir, 0o700))
				}
				must(t, os.WriteFile(filepath.Join(a, "f"), []byte("payload"), 0o600))
				root := "ssh://fixture" + strings.ReplaceAll(tc.root, "@ELSEWHERE", filepath.Join(base, "elsewhere"))
				out, code := runCLI(t, e.bin, st, []string{a, root, "-batch", "-ui", "text", "-dumbtty", "-sshcmd", standInSSH(t, st, home), "-servercmd", e.bin})
				if code != 0 {
					t.Fatalf("%s: exit %d\n%s", root, code, out)
				}
				if data, err := os.ReadFile(filepath.Join(want, "f")); err != nil || string(data) != "payload" {
					t.Fatalf("%s did not synchronize %s: %q, %v\n%s", root, want, data, err, out)
				}
			})
		}
	}
}

// The port sends its own bare command name, as the reference sends `unison`,
// so the host resolves it instead of receiving this machine's path.
func TestSSHDefaultServerCommand(t *testing.T) {
	base := t.TempDir()
	a, st, home := filepath.Join(base, "a"), filepath.Join(base, "state"), filepath.Join(base, "home")
	for _, dir := range []string{a, st, home} {
		must(t, os.MkdirAll(dir, 0o700))
	}
	must(t, os.WriteFile(filepath.Join(a, "f"), []byte("payload"), 0o600))
	port := goBin(t)
	standIn := standInSSH(t, st, home, filepath.Dir(port))
	out, code := runCLI(t, port, st, []string{a, "ssh://fixture", "-batch", "-ui", "text", "-dumbtty", "-sshcmd", standIn})
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	args, err := os.ReadFile(standIn + ".args")
	must(t, err)
	if want := "fixture\n-e\nnone\n'" + filepath.Base(port) + "' -server\n"; string(args) != want {
		t.Fatalf("ssh arguments = %q, want %q", args, want)
	}
	if data, err := os.ReadFile(filepath.Join(home, "f")); err != nil || string(data) != "payload" {
		t.Fatalf("server found on PATH did not synchronize: %q, %v", data, err)
	}
}

// The two programs speak different protocols, so a host that answers with
// the reference server has to be reported as such.
func TestSSHReferenceServerIsRejected(t *testing.T) {
	base := t.TempDir()
	a, st, home := filepath.Join(base, "a"), filepath.Join(base, "state"), filepath.Join(base, "home")
	for _, dir := range []string{a, st, home} {
		must(t, os.MkdirAll(dir, 0o700))
	}
	must(t, os.WriteFile(filepath.Join(a, "f"), []byte("payload"), 0o600))
	ref := refBin(t)
	out, code := runCLI(t, goBin(t), st, []string{a, "ssh://fixture", "-batch", "-ui", "text", "-dumbtty", "-sshcmd", standInSSH(t, st, home), "-servercmd", ref})
	if code != 3 || !strings.Contains(out, `the remote command "`+ref+` -server" is the OCaml Unison`) {
		t.Fatalf("exit %d, want 3 naming the reference server\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(home, "f")); !os.IsNotExist(err) {
		t.Fatalf("replica changed without a usable server: %v", err)
	}
}
