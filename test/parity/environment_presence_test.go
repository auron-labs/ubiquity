package parity

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func runWithEnvironment(t *testing.T, bin, cwd, state string, args []string, values map[string]*string) (string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = cwd
	for _, entry := range runEnvironment(state, args) {
		key, _, _ := strings.Cut(entry, "=")
		if _, replace := values[key]; !replace {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	for key, value := range values {
		if value != nil {
			cmd.Env = append(cmd.Env, key+"="+*value)
		}
	}
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("command timeout: %s", out)
	}
	if err == nil {
		return string(out), 0
	}
	exit := &exec.ExitError{}
	if errors.As(err, &exit) {
		return string(out), exit.ExitCode()
	}
	t.Fatal(err)
	return "", -1
}

func TestEmptyUnisonEnvironment(t *testing.T) {
	for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
		for _, mode := range []string{"local", "ssh", "server"} {
			t.Run(mode+"/"+engine.name, func(t *testing.T) {
				base := t.TempDir()
				a, b, home := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "home")
				for _, dir := range []string{a, b, home} {
					must(t, os.Mkdir(dir, 0o700))
				}
				applyOp(t, a, FileOp{Op: "write", Path: "f", Data: "untouched"})
				args := []string{a, b, "-batch", "-log=false"}
				want := 3
				if mode == "ssh" {
					args[1] = "ssh://localhost/" + b
				}
				if mode == "server" {
					args = []string{"-server"}
					want = 1
				}
				empty := ""
				out, code := runWithEnvironment(t, engine.bin, base, filepath.Join(base, "unused"), args, map[string]*string{"UNISON": &empty, "HOME": &home})
				if code != want || !strings.Contains(out, "mkdir") {
					t.Fatalf("exit %d, want %d state-directory failure: %s", code, want, out)
				}
				checkFiles(t, []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "untouched"}, {Side: 2, Path: "f", Kind: "absent"}}, a, b, base)
				for _, path := range []string{filepath.Join(home, ".unison"), filepath.Join(base, "default.prf"), filepath.Join(base, "default.pkl")} {
					if _, err := os.Lstat(path); !os.IsNotExist(err) {
						t.Fatalf("unexpected profile/state creation at %s: %v", path, err)
					}
				}
			})
		}
	}
}

func TestEmptyBackupEnvironment(t *testing.T) {
	for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
		for _, mode := range []string{"backup-empty", "mirror-empty", "both-unset"} {
			t.Run(mode+"/"+engine.name, func(t *testing.T) {
				base := t.TempDir()
				a, b, state, fallback, mirror := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state"), filepath.Join(base, "fallback"), filepath.Join(base, "mirror")
				for _, dir := range []string{a, b, state} {
					must(t, os.Mkdir(dir, 0o700))
				}
				for _, root := range []string{a, b} {
					applyOp(t, root, FileOp{Op: "write", Path: "f", Data: "original", Mtime: 1000})
				}
				empty := ""
				values := map[string]*string{"UNISONBACKUPDIR": nil, "UNISONMIRRORDIR": nil}
				switch mode {
				case "backup-empty":
					values["UNISONBACKUPDIR"], values["UNISONMIRRORDIR"] = &empty, &mirror
				case "mirror-empty":
					values["UNISONMIRRORDIR"] = &empty
				}
				args := []string{a, b, "-batch", "-log=false", "-backup", "Name f", "-backuploc", "central", "-backupdir", fallback}
				if out, code := runWithEnvironment(t, engine.bin, base, state, args, values); code != 0 {
					t.Fatalf("initial sync exit %d: %s", code, out)
				}
				applyOp(t, a, FileOp{Op: "write", Path: "f", Data: "replacement", Mtime: 2000})
				if out, code := runWithEnvironment(t, engine.bin, base, state, args, values); code != 0 {
					t.Fatalf("replacement exit %d: %s", code, out)
				}
				dir := base
				if mode == "both-unset" {
					dir = fallback
				}
				data, err := os.ReadFile(filepath.Join(dir, "f"))
				must(t, err)
				if string(data) != "original" {
					t.Fatalf("backup content = %q", data)
				}
				checkFiles(t, []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "replacement"}}, a, b, state)
				for _, absent := range []string{mirror, fallback} {
					if absent == dir {
						continue
					}
					if _, err := os.Lstat(absent); !os.IsNotExist(err) {
						t.Fatalf("lower-precedence directory used: %s: %v", absent, err)
					}
				}
			})
		}
	}
}

func TestMissingHomeEnvironment(t *testing.T) {
	for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
		for _, mode := range []string{"version", "help", "malformed", "server", "sync", "empty-home", "empty-state"} {
			t.Run(mode+"/"+engine.name, func(t *testing.T) {
				base := t.TempDir()
				args := []string{"-version"}
				values := map[string]*string{"UNISON": nil, "HOME": nil}
				want := 2
				empty := ""
				switch mode {
				case "help":
					args = []string{"-help"}
				case "malformed":
					args = []string{"-not-an-option"}
				case "server":
					args = []string{"-server"}
				case "sync":
					args = []string{"a", "b", "-batch"}
				case "empty-home":
					values["HOME"], want = &empty, 0
				case "empty-state":
					values["UNISON"], want = &empty, 0
				}
				out, code := runWithEnvironment(t, engine.bin, base, filepath.Join(base, "unused"), args, values)
				if code != want || want == 2 && !strings.Contains(out, "HOME") {
					t.Fatalf("exit %d, want %d: %s", code, want, out)
				}
				entries, err := os.ReadDir(base)
				must(t, err)
				if len(entries) != 0 {
					t.Fatalf("early command created files: %v", entries)
				}
			})
		}
	}
}
