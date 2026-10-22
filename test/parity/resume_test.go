package parity

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The first copy program leaves the same 1 MiB + 1 prefix as upstream's
// RPC append test; the next process must invoke copyprogrest to finish it.
func TestExternalCopyResume(t *testing.T) {
	checkCopyResume(t, false)
}

func TestBuiltinCopyResume(t *testing.T) {
	checkCopyResume(t, true)
}

func checkCopyResume(t *testing.T, builtin bool) {
	t.Helper()
	for _, remote := range []bool{false, true} {
		if builtin && !remote {
			continue
		}
		transport := "local-bypass"
		if remote {
			transport = "ssh"
		}
		t.Run(transport, func(t *testing.T) {
			if remote && !sshAvail() {
				t.Skip("ssh -o BatchMode=yes localhost unavailable")
			}
			for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
				t.Run(engine.name, func(t *testing.T) {
					base := t.TempDir()
					a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
					for _, dir := range []string{a, b, state} {
						must(t, os.MkdirAll(dir, 0o700))
					}
					contents := strings.Repeat(".", 1024*1024+32)
					must(t, os.WriteFile(filepath.Join(b, "payload"), []byte(contents), 0o644))
					interrupt := filepath.Join(state, "interrupt-copy")
					resume := filepath.Join(state, "resume-copy")
					// Loopback replicas share a filesystem, so the fault injector can
					// read the remote source directly without depending on rsync timing.
					must(t, os.WriteFile(interrupt, []byte("#!/bin/sh\nset -eu\nprintf started > \"$0.started\"\nsource=$1\ncase $source in localhost:*) source=${source#localhost:} ;; esac\nhead -c 1048577 \"$source\" > \"$2\"\nexit 1\n"), 0o700))
					must(t, os.WriteFile(resume, []byte("#!/bin/sh\nset -eu\nprintf resumed > \"$0.started\"\nexec rsync --partial --append-verify \"$@\"\n"), 0o700))
					flags := []string{"-copythreshold", "0", "-copyprog", interrupt, "-copyprogrest", resume}
					run := func() (string, int) {
						if !remote {
							return runOne(t, engine.bin, a, b, state, flags)
						}
						return runOneSSH(t, engine.bin, a, "ssh://localhost//"+b, state, engine.bin, flags)
					}
					out, code := run()
					if !remote {
						// Upstream bypasses external copy programs for local transfers.
						if code != 0 {
							t.Errorf("local copy exit=%d want=0\n%s", code, out)
						}
						checkFiles(t, []FileCheck{{Side: 4, Path: "interrupt-copy.started", Kind: "absent"}, {Side: 4, Path: "resume-copy.started", Kind: "absent"}, {Side: 1, Path: "payload", Kind: "file", Data: contents}}, a, b, state)
						return
					}
					if code != 2 {
						t.Errorf("interrupted copy exit=%d want=2\n%s", code, out)
					}
					checkFiles(t, []FileCheck{{Side: 4, Path: "interrupt-copy.started", Kind: "file", Data: "started"}, {Side: 1, Path: "payload", Kind: "absent"}}, a, b, state)
					entries, err := os.ReadDir(a)
					must(t, err)
					partial := 0
					for _, entry := range entries {
						data, err := os.ReadFile(filepath.Join(a, entry.Name()))
						must(t, err)
						if string(data) == contents[:1048577] {
							partial++
						}
					}
					if partial != 1 {
						t.Errorf("interrupted copy left %d valid partial files, want 1", partial)
					}
					if builtin {
						flags = []string{"-copythreshold", "-1", "-debug", "copy"}
					}
					out, code = run()
					if code != 0 {
						t.Errorf("resumed copy exit=%d want=0\n%s", code, out)
					}
					markerKind := "file"
					if builtin {
						markerKind = "absent"
						if !strings.Contains(out, "bytes previously transferred for file payload") {
							t.Errorf("built-in transfer did not reuse the verified prefix\n%s", out)
						}
					}
					checkFiles(t, []FileCheck{{Side: 4, Path: "resume-copy.started", Kind: markerKind, Data: "resumed"}, {Side: 1, Path: "payload", Kind: "file", Data: contents}, {Side: 2, Path: "payload", Kind: "file", Data: contents}}, a, b, state)
					entries, err = os.ReadDir(a)
					must(t, err)
					if len(entries) != 1 || entries[0].Name() != "payload" {
						t.Errorf("resume left staging files: %v", entries)
					}
				})
			}
		})
	}
}
