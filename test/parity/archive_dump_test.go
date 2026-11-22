package parity

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/aaronflorey/unison-rs/internal/replica"
)

func TestArchiveDumpLifecycle(t *testing.T) {
	for _, remote := range []bool{false, true} {
		lane := "local"
		if remote {
			lane = "ssh"
		}
		for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
			t.Run(lane+"/"+engine.name, func(t *testing.T) {
				base := t.TempDir()
				a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
				for _, dir := range []string{a, b, state} {
					must(t, os.Mkdir(dir, 0o700))
				}
				uri := b
				if remote {
					uri = "ssh://localhost/" + b
					if engine.name == "port" {
						uri = "ssh://localhost" + b
					}
				}
				run := func(want int, flags ...string) string {
					t.Helper()
					var out string
					var code int
					if remote {
						out, code = runOneSSH(t, engine.bin, a, uri, state, engine.bin, flags)
					} else {
						out, code = runOne(t, engine.bin, a, b, state, flags)
					}
					if code != want {
						t.Fatalf("exit %d want %d: %s", code, want, out)
					}
					return out
				}
				applyOp(t, a, FileOp{Op: "write", Path: "f", Data: "original"})
				seed := run(0, "-dumparchives", "-showarchive")
				paths := map[string]string{}
				for _, match := range regexp.MustCompile(`Archive name is ([^;]+);[^\n]*hashcode is ([0-9a-f]{32})`).FindAllStringSubmatch(seed, -1) {
					dir := state
					if remote && strings.HasSuffix(match[1], "/"+b) {
						dir = filepath.Join(state, "remote-state")
					}
					paths[match[1]] = filepath.Join(dir, "ar"+match[2]+".unison.dump")
				}
				if len(paths) != 2 {
					t.Fatalf("expected both dump names: %v\n%s", paths, seed)
				}
				readDumps := func(empty bool, digest string) map[string][]byte {
					t.Helper()
					data := map[string][]byte{}
					for root, path := range paths {
						body, err := os.ReadFile(path)
						must(t, err)
						info, err := os.Stat(path)
						must(t, err)
						if info.Mode().Perm() != 0o600 {
							t.Fatalf("dump %s mode %o", path, info.Mode().Perm())
						}
						if !bytes.Contains(body, []byte(root)) {
							t.Fatalf("dump %s omits root identity", path)
						}
						marker := "No archive"
						if engine.name == "port" {
							marker = `"noArchive": true`
						}
						if bytes.Contains(body, []byte(marker)) != empty {
							t.Fatalf("wrong pre-scan archive state in %s: %s", path, body)
						}
						if digest != "" && !bytes.Contains(body, []byte(digest)) {
							t.Fatalf("dump %s lost the loaded fingerprint %s: %s", path, digest, body)
						}
						data[path] = body
					}
					return data
				}
				readDumps(true, "")
				checkFiles(t, []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "original"}}, a, b, state)
				applyOp(t, a, FileOp{Op: "write", Path: "f", Data: "replacement"})
				run(0, "-dumparchives")
				digest := fmt.Sprintf("%x", md5.Sum([]byte("original")))
				if engine.name == "port" {
					digest = fmt.Sprintf("%x", sha256.Sum256([]byte("original")))
				}
				before := readDumps(false, digest)
				applyOp(t, a, FileOp{Op: "write", Path: "f", Data: "third version"})
				run(0, "-dumparchives", "-dumparchives=false")
				run(0, "-testserver", "-dumparchives")
				for path, old := range before {
					body, err := os.ReadFile(path)
					must(t, err)
					if !bytes.Equal(old, body) {
						t.Fatalf("disabled/connection-only dump changed %s", path)
					}
				}
				run(0, "-dumparchives", "-ignorearchives", "-prefer", a)
				readDumps(true, "")
				checkFiles(t, []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "third version"}}, a, b, state)
				var blocked string
				for _, path := range paths {
					if filepath.Dir(path) == state {
						blocked = path
						break
					}
				}
				if blocked == "" {
					t.Fatal("missing client dump path")
				}
				must(t, os.Remove(blocked))
				must(t, os.Mkdir(blocked, 0o700))
				applyOp(t, a, FileOp{Op: "write", Path: "f", Data: "fourth version pending"})
				run(3, "-dumparchives")
				checkFiles(t, []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "third version"}}, a, b, state)
				must(t, os.Remove(blocked))
				run(0, "-dumparchives")
				checkFiles(t, []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "fourth version pending"}}, a, b, state)
				for _, path := range paths {
					must(t, os.Chmod(path, 0o444))
					applyOp(t, a, FileOp{Op: "write", Path: "f", Data: "fifth version pending"})
					run(3, "-dumparchives")
					checkFiles(t, []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "fourth version pending"}}, a, b, state)
					must(t, os.Chmod(path, 0o600))
				}
				run(0, "-dumparchives")
				checkFiles(t, []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "fifth version pending"}}, a, b, state)
			})
		}
	}
}

type archiveDumpFailureReader struct{}

func (archiveDumpFailureReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestNativeRemoteArchiveDumpStream(t *testing.T) {
	base := t.TempDir()
	root, state := filepath.Join(base, "root"), filepath.Join(base, "remote-state")
	must(t, os.Mkdir(root, 0o700))
	must(t, os.Mkdir(state, 0o700))
	quote := func(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'" }
	wrapper := filepath.Join(base, "server")
	must(t, os.WriteFile(wrapper, []byte("#!/bin/sh\nexport UNISON="+quote(state)+"\nexec "+quote(goBin(t))+" \"$@\"\n"), 0o700))
	parsed, err := replica.ParseRoot("ssh://localhost" + root)
	must(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	target, err := replica.Open(ctx, parsed, replica.SSHOptions{ServerCmd: wrapper, SSHArgs: "-o BatchMode=yes -o ConnectTimeout=5"})
	must(t, err)
	defer target.Close()
	name := "ar" + strings.Repeat("c", 32) + ".unison.dump"
	body := strings.Repeat("native archive metadata\n", 50000)
	must(t, target.DumpArchive("/client-state-must-not-be-used", name, strings.NewReader(body)))
	path := filepath.Join(state, name)
	data, err := os.ReadFile(path)
	must(t, err)
	if string(data) != body {
		t.Fatalf("multi-frame dump truncated: %d want %d", len(data), len(body))
	}
	failed := io.MultiReader(strings.NewReader(strings.Repeat("partial", 50000)), archiveDumpFailureReader{})
	if err := target.DumpArchive("/client-state-must-not-be-used", name, failed); err == nil {
		t.Fatal("aborted remote dump reported success")
	}
	data, err = os.ReadFile(path)
	must(t, err)
	if string(data) != body {
		t.Fatal("aborted stream replaced the complete dump")
	}
	must(t, target.DumpArchive("/client-state-must-not-be-used", name, strings.NewReader("replacement")))
	data, err = os.ReadFile(path)
	must(t, err)
	if string(data) != "replacement" {
		t.Fatal("stream did not recover after abort")
	}
	info, err := os.Stat(path)
	must(t, err)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("remote archive metadata mode %o", info.Mode().Perm())
	}
	entries, err := os.ReadDir(state)
	must(t, err)
	if len(entries) != 1 {
		t.Fatalf("aborted stream left temporary metadata: %v", entries)
	}
}
