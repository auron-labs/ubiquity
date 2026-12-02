package parity

import (
	"bytes"
	"crypto/md5"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestArchiveDumpLifecycle(t *testing.T) {
	for _, l := range lanes {
		for _, engine := range engines(t) {
			t.Run(l.name+"/"+engine.name, func(t *testing.T) {
				base := t.TempDir()
				a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
				for _, dir := range []string{a, b, state} {
					must(t, os.Mkdir(dir, 0o700))
				}
				run := func(want int, flags ...string) string {
					t.Helper()
					out, code := l.runOne(t, engine, a, b, state, flags)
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
					if l.remote && strings.HasSuffix(match[1], "/"+b) {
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
