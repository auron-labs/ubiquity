package parity

import (
	"os"
	"path/filepath"
	"regexp"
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
					must(t, os.Mkdir(dir, 0700))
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
				must(t, os.WriteFile(filepath.Join(a, "f"), []byte("original"), 0644))
				seed := run(0, "-showarchive")
				var lock string
				if engine.name == "reference" {
					match := regexp.MustCompile(`hashcode is ([0-9a-f]{32})`).FindStringSubmatch(seed)
					if match == nil {
						t.Fatalf("missing archive identity: %s", seed)
					}
					lock = filepath.Join(state, "lk"+match[1])
				} else {
					paths, err := filepath.Glob(filepath.Join(state, "db", "ar*.db"))
					must(t, err)
					if len(paths) != 1 {
						t.Fatalf("archive paths: %v", paths)
					}
					lock = paths[0] + ".lock"
				}
				must(t, os.WriteFile(lock, nil, 0600))
				must(t, os.WriteFile(filepath.Join(a, "f"), []byte("replacement"), 0644))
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
