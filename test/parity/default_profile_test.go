package parity

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestDefaultProfilePersistence(t *testing.T) {
	for _, remote := range []bool{false, true} {
		lane := "local"
		if remote {
			lane = "ssh"
		}
		for _, engine := range []struct{ name, bin, ext string }{{"reference", refBin(t), "prf"}, {"port", goBin(t), "pkl"}} {
			t.Run(lane+"/"+engine.name, func(t *testing.T) {
				if remote && !sshAvail() {
					t.Skip("loopback SSH unavailable")
				}
				base := replicaTempDir(t)
				a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
				for _, dir := range []string{a, b, state} {
					must(t, os.MkdirAll(dir, 0o700))
				}
				applyOp(t, a, FileOp{Op: "write", Path: "first", Data: "initial"})
				root := b
				var output string
				var code int
				flags := []string{"-label", "temporary"}
				if remote {
					root = "ssh://localhost" + b
					if engine.name == "reference" {
						root = "ssh://localhost//" + b
					}
					output, code = runOneSSH(t, engine.bin, a, root, state, engine.bin, flags)
				} else {
					output, code = runOne(t, engine.bin, a, b, state, flags)
				}
				if code != 0 {
					t.Fatalf("initial sync exit %d\n%s", code, output)
				}
				path := filepath.Join(state, "default."+engine.ext)
				info, err := os.Stat(path)
				must(t, err)
				if info.Mode().Perm() != 0o600 {
					t.Fatalf("profile mode %o", info.Mode().Perm())
				}
				data, err := os.ReadFile(path)
				must(t, err)
				if strings.Contains(string(data), "temporary") {
					t.Fatal("command-line override persisted in default profile")
				}
				prefs := "\nroot = " + a + "\nroot = " + root + "\nlabel = Persisted default\n"
				if engine.name == "port" {
					prefs = "\nroots = new Listing {\n" + strconv.Quote(a) + "\n" + strconv.Quote(root) + "\n}\nlabel = \"Persisted default\"\n"
				}
				must(t, os.WriteFile(path, append(data, []byte(prefs)...), 0o600))
				applyOp(t, a, FileOp{Op: "write", Path: "second", Data: "restart"})
				args := []string{"-i", "-batch", "-dumbtty", "-ui", "text"}
				if remote {
					args = append(args, "-servercmd", filepath.Join(state, "remote-server"))
				}
				output, code = runCLI(t, engine.bin, state, args, "d\n")
				if code != 0 || !strings.Contains(output, "Persisted default") || !strings.Contains(output, "Profile default selected") {
					t.Fatalf("persisted profile not selectable: exit %d\n%s", code, output)
				}
				checkFiles(t, []FileCheck{{Side: 2, Path: "second", Kind: "file", Data: "restart"}}, a, b, state)
			})
		}
	}
}

func TestDefaultProfileCreationErrors(t *testing.T) {
	for _, name := range []string{"before-root-validation", "unwritable-state", "explicit-missing-default"} {
		for _, engine := range []struct{ name, bin, ext string }{{"reference", refBin(t), "prf"}, {"port", goBin(t), "pkl"}} {
			t.Run(name+"/"+engine.name, func(t *testing.T) {
				state := t.TempDir()
				blocked := name == "unwritable-state"
				if blocked {
					must(t, os.Chmod(state, 0o500))
					t.Cleanup(func() { _ = os.Chmod(state, 0o700) })
				}
				args := []string{"-batch", "-dumbtty"}
				if name == "explicit-missing-default" {
					args = append(args, "default")
				}
				output, code := runCLI(t, engine.bin, state, args, "\n")
				want := 1
				if blocked {
					want = 3
				}
				if code != want {
					t.Fatalf("exit %d want %d\n%s", code, want, output)
				}
				_, err := os.Stat(filepath.Join(state, "default."+engine.ext))
				if name == "before-root-validation" && err != nil || name != "before-root-validation" && !os.IsNotExist(err) {
					t.Fatalf("unexpected default profile persistence: %v", err)
				}
			})
		}
	}
}
