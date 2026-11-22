package parity

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestArchiveLockLifecycle(t *testing.T) {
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
				run := func(want int, flags ...string) string {
					t.Helper()
					var out string
					var code int
					if remote {
						uri := "ssh://localhost/" + b
						if engine.name == "port" {
							uri = "ssh://localhost" + b
						}
						out, code = runOneSSH(t, engine.bin, a, uri, state, engine.bin, flags)
					} else {
						out, code = runOne(t, engine.bin, a, b, state, flags)
					}
					if code != want {
						t.Fatalf("exit %d want %d: %s", code, want, out)
					}
					return out
				}
				must(t, os.WriteFile(filepath.Join(a, "f"), []byte("original"), 0o644))
				seed := run(0, "-showarchive")
				var lock string
				if engine.name == "reference" {
					for _, match := range regexp.MustCompile(`Archive name is ([^;]+);[^\n]*hashcode is ([0-9a-f]{32})`).FindAllStringSubmatch(seed, -1) {
						if strings.HasSuffix(match[1], a) {
							lock = filepath.Join(state, "lk"+match[2])
						}
					}
					if lock == "" {
						t.Fatalf("missing archive identity: %s", seed)
					}
				} else {
					paths, err := filepath.Glob(filepath.Join(state, "db", "ar*.db"))
					must(t, err)
					if len(paths) != 1 {
						t.Fatalf("archive paths: %v", paths)
					}
					lock = paths[0] + ".lock"
				}
				must(t, os.WriteFile(lock, nil, 0o600))
				must(t, os.WriteFile(filepath.Join(a, "f"), []byte("replacement"), 0o644))
				run(3)
				run(3, "-ignorelocks=true", "-ignorelocks=false")
				run(0, "-testserver")
				if _, err := os.Stat(lock); err != nil {
					t.Fatalf("refusal removed lock: %v", err)
				}
				data, err := os.ReadFile(filepath.Join(b, "f"))
				must(t, err)
				if string(data) != "original" {
					t.Fatalf("locked run changed replica: %q", data)
				}
				run(0, "-ignorelocks")
				if _, err := os.Stat(lock); !os.IsNotExist(err) {
					t.Fatalf("override left stale lock: %v", err)
				}
				run(0)
				data, err = os.ReadFile(filepath.Join(b, "f"))
				must(t, err)
				if string(data) != "replacement" {
					t.Fatalf("override lost update: %q", data)
				}
			})
		}
	}
}

func TestNativeArchiveLockLegacyAlias(t *testing.T) {
	for _, remote := range []bool{false, true} {
		t.Run(strconv.FormatBool(remote), func(t *testing.T) {
			base := t.TempDir()
			a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
			for _, dir := range []string{a, b, state} {
				must(t, os.Mkdir(dir, 0o700))
			}
			run := func(want int, flags ...string) {
				t.Helper()
				var out string
				var code int
				if remote {
					out, code = runOneSSH(t, goBin(t), a, "ssh://localhost"+b, state, goBin(t), flags)
				} else {
					out, code = runOne(t, goBin(t), a, b, state, flags)
				}
				if code != want {
					t.Fatalf("exit %d want %d: %s", code, want, out)
				}
			}
			must(t, os.WriteFile(filepath.Join(a, "f"), []byte("original"), 0o644))
			run(0)
			paths, err := filepath.Glob(filepath.Join(state, "db", "ar*.db"))
			must(t, err)
			if len(paths) != 1 {
				t.Fatalf("archive paths: %v", paths)
			}
			canonical := paths[0]
			legacy := filepath.Join(filepath.Dir(canonical), "legacy.db")
			for _, suffix := range []string{"", "-wal", "-shm"} {
				if err := os.Rename(canonical+suffix, legacy+suffix); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
			}
			must(t, os.Symlink(filepath.Base(legacy), canonical))
			must(t, os.WriteFile(legacy+".lock", nil, 0o600))
			must(t, os.WriteFile(filepath.Join(a, "f"), []byte("replacement"), 0o644))
			run(3)
			data, err := os.ReadFile(filepath.Join(b, "f"))
			must(t, err)
			if string(data) != "original" {
				t.Fatalf("alias bypassed lock: %q", data)
			}
			run(0, "-ignorelocks")
			if _, err := os.Stat(legacy + ".lock"); !os.IsNotExist(err) {
				t.Fatalf("override retained physical lock: %v", err)
			}
			run(0)
			data, err = os.ReadFile(filepath.Join(b, "f"))
			must(t, err)
			if string(data) != "replacement" {
				t.Fatalf("alias recovery lost data: %q", data)
			}
		})
	}
}
