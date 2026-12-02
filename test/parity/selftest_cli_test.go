package parity

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNativeSelftest(t *testing.T) {
	port := engine{name: "port", bin: goBin(t)}
	for _, lane := range []string{"automatic-roots", "local", "ssh"} {
		t.Run(lane, func(t *testing.T) {
			base := t.TempDir()
			state := filepath.Join(base, "test-state")
			must(t, os.Mkdir(state, 0o700))
			a, b := filepath.Join(base, "test-a"), filepath.Join(base, "test-b")
			args := []string{"-selftest", "-ui", "text", "-batch", "-log=false"}
			if lane != "automatic-roots" {
				for _, root := range []string{a, b} {
					must(t, os.Mkdir(root, 0o700))
					must(t, os.WriteFile(filepath.Join(root, "sentinel"), []byte("cleared by requested tests"), 0o600))
				}
				l := localLane
				if lane == "ssh" {
					l = sshLane
					out, code := l.runOne(t, port, a, b, state, []string{"-selftest=false", "-testserver"})
					if code != 0 {
						t.Fatalf("prepare SSH connection: %d %s", code, out)
					}
					args = append(args, "-servercmd", filepath.Join(state, "remote-server"), "-sshargs", "-o BatchMode=yes -o ConnectTimeout=5")
				}
				args = append(args, a, l.root(port, b))
			}
			cmd := exec.Command(port.bin, args...)
			cmd.Dir = state
			cmd.Env = append(runEnvironment(state, args), "PKL_EXEC=/selftest-must-not-evaluate-profiles")
			var output strings.Builder
			cmd.Stdout, cmd.Stderr = &output, &output
			code := runCommand(t, cmd, 3*time.Minute)
			out := output.String()
			if code != 0 || !strings.Contains(out, "Success :-)") || !strings.Contains(out, "fastercheckUNSAFE-1") || !strings.Contains(out, "moves-1-non-rename") {
				t.Fatalf("native %s selftest: exit %d\n%s", lane, code, out)
			}
			if lane == "ssh" && !strings.Contains(out, "rpc-merge") {
				t.Fatal("remote suite did not execute RPC cases")
			}
			if _, err := os.Stat(filepath.Join(state, "default.pkl")); !os.IsNotExist(err) {
				t.Fatalf("selftest created/evaluated default profile: %v", err)
			}
			if lane != "automatic-roots" {
				for _, root := range []string{a, b} {
					if _, err := os.Stat(filepath.Join(root, "sentinel")); !os.IsNotExist(err) {
						t.Fatalf("selftest did not clear approved roots: %v", err)
					}
				}
			}
		})
	}
}

func TestSelftestStartup(t *testing.T) {
	for _, engine := range engines(t) {
		for _, scenario := range []string{"false-skips-profile", "last-false-syncs", "named-profile-skipped", "false-no-roots", "testserver-priority", "unsafe-roots", "unsafe-backup", "missing-profile", "version-priority"} {
			t.Run(engine.name+"/"+scenario, func(t *testing.T) {
				// test.ml accepts any root or backup path containing "test",
				// and t.TempDir's path is named after this test.
				base, err := os.MkdirTemp("", "unison-selfcheck-") //nolint:usetesting // t.TempDir paths contain "test"
				must(t, err)
				t.Cleanup(func() { _ = os.RemoveAll(base) })
				state := filepath.Join(base, "state")
				a, b := filepath.Join(base, "test-a"), filepath.Join(base, "test-b")
				if scenario == "unsafe-roots" {
					a, b = filepath.Join(base, "a"), filepath.Join(base, "b")
				}
				for _, dir := range []string{a, b, state} {
					must(t, os.Mkdir(dir, 0o700))
				}
				must(t, os.WriteFile(filepath.Join(a, "payload"), []byte("must survive"), 0o600))
				must(t, os.WriteFile(filepath.Join(b, "sentinel"), []byte("must survive"), 0o600))
				profile := filepath.Join(state, "default."+engine.ext)
				must(t, os.WriteFile(profile, []byte("invalid profile: must not load"), 0o600))
				args, want := []string{a, b, "-batch", "-ui", "text", "-selftest=false"}, 0
				syncs := scenario == "false-skips-profile" || scenario == "last-false-syncs" || scenario == "named-profile-skipped"
				switch scenario {
				case "last-false-syncs":
					args = append(args, "-selftest", "-selftest=false")
				case "named-profile-skipped":
					must(t, os.WriteFile(filepath.Join(state, "named."+engine.ext), []byte("invalid profile: must not load"), 0o600))
					args = append([]string{"named"}, args...)
				case "false-no-roots":
					args, want = []string{"-selftest=false", "-batch"}, 1
				case "testserver-priority":
					args = append(args, "-selftest", "-testserver")
				case "unsafe-roots", "unsafe-backup":
					args, want = append(args, "-selftest", "-backupdir", filepath.Join(base, "plain-backup")), 3
				case "missing-profile":
					args, want = []string{"nonexistent", "-selftest"}, 1
				case "version-priority":
					args = append(args, "-selftest", "-version")
				}
				out, code := runCLI(t, engine.bin, state, args)
				if code != want {
					t.Fatalf("exit %d want %d: %s", code, want, out)
				}
				if strings.Contains(out, "Success :-)") {
					t.Fatal("unexpected full suite execution")
				}
				for _, path := range []string{filepath.Join(a, "payload"), filepath.Join(b, "sentinel")} {
					data, err := os.ReadFile(path)
					must(t, err)
					if string(data) != "must survive" {
						t.Fatal("startup mode changed original data")
					}
				}
				_, err = os.Stat(filepath.Join(b, "payload"))
				if (err == nil) != syncs {
					t.Fatalf("ordinary sync = %v, want %t: %s", err, syncs, out)
				}
				data, err := os.ReadFile(profile)
				must(t, err)
				if string(data) != "invalid profile: must not load" {
					t.Fatal("selftest startup modified profile")
				}
			})
		}
	}
}
