package parity

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPreferenceFileActions(t *testing.T) {
	for _, remote := range []bool{false, true} {
		for _, engine := range []struct{ name, bin, ext string }{{"reference", refBin(t), "prf"}, {"port", goBin(t), "pkl"}} {
			for _, scenario := range []string{"nested", "earlier-cli", "later-cli", "exact-first", "suffix-fallback", "bad-boolean", "cli-only", "missing", "version-priority"} {
				t.Run(fmt.Sprintf("ssh=%t/%s/%s", remote, engine.name, scenario), func(t *testing.T) {
					base := t.TempDir()
					a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
					for _, dir := range []string{a, b, state} {
						must(t, os.Mkdir(dir, 0o700))
					}
					run := func(want int, flags ...string) {
						t.Helper()
						flags = append([]string{"-times"}, flags...)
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
					}
					run(0)
					profile := filepath.Join(state, "default."+engine.ext)
					data, err := os.ReadFile(profile)
					must(t, err)
					extra := "ignore = Name profile-only\n"
					if engine.name == "port" {
						extra = "ignore = new Listing { \"Name profile-only\" }\n"
					}
					must(t, os.WriteFile(profile, append(data, []byte("\n"+extra)...), 0o600))
					for name, text := range map[string]string{
						"fragment":     "\xef\xbb\xbf# comment\r\nignore = Name file-first\r\nsource nested\\ file\ninclude chosen\nsource? absent\ninclude? absent\nignore = Name file-last\n",
						"nested file":  "ignore = Name file-middle\nforce = newer\n",
						"chosen":       "force = newer\n",
						"chosen.prf":   "force = older\n",
						"fallback.prf": "force = newer\n",
					} {
						must(t, os.WriteFile(filepath.Join(state, name), []byte(text), 0o600))
					}
					for _, root := range []string{a, b} {
						value, seconds := "old", int64(1000000000)
						if root == b {
							value, seconds = "new", seconds+10
						}
						must(t, os.WriteFile(filepath.Join(root, "f"), []byte(value), 0o600))
						stamp := time.Unix(seconds, 0)
						must(t, os.Chtimes(filepath.Join(root, "f"), stamp, stamp))
					}
					flags, want, expected := []string{"-source", "fragment"}, 0, "new"
					switch scenario {
					case "nested":
						flags = append([]string{"-ignore", "Name cli-before"}, flags...)
						flags = append(flags, "-ignore", "Name cli-after")
						for _, name := range []string{"profile-only", "file-first", "file-middle", "file-last", "cli-before", "cli-after"} {
							must(t, os.WriteFile(filepath.Join(a, name), []byte("ignored"), 0o600))
						}
					case "earlier-cli":
						flags = append([]string{"-force", "older"}, flags...)
					case "later-cli":
						flags = append(flags, "-force", "older")
						expected = "old"
					case "exact-first":
						flags = []string{"-include", "chosen"}
					case "suffix-fallback":
						flags = []string{"-include", "fallback"}
					case "bad-boolean", "cli-only":
						text := "batch = yes"
						if scenario == "cli-only" {
							text = "testserver = true"
						}
						must(t, os.WriteFile(filepath.Join(state, "fragment"), []byte(text), 0o600))
						want = 3
					case "missing":
						flags, want = []string{"-source", "absent"}, 3
					case "version-priority":
						flags = []string{"-source", "absent", "-version"}
					}
					run(want, flags...)
					for _, root := range []string{a, b} {
						value, err := os.ReadFile(filepath.Join(root, "f"))
						must(t, err)
						if want != 0 || scenario == "version-priority" {
							expected = "old"
							if root == b {
								expected = "new"
							}
						}
						if string(value) != expected {
							t.Fatalf("wrong selected content in %s: %q want %q", root, value, expected)
						}
					}
					if scenario == "nested" {
						entries, err := os.ReadDir(b)
						must(t, err)
						for _, entry := range entries {
							if entry.Name() != "f" && !strings.HasPrefix(entry.Name(), ".unison.") {
								t.Fatalf("ignored file propagated: %s", entry.Name())
							}
						}
					}
				})
			}
		}
	}
}

func TestPreferenceFileStartup(t *testing.T) {
	for _, engine := range []struct{ name, bin, ext string }{{"reference", refBin(t), "prf"}, {"port", goBin(t), "pkl"}} {
		for _, scenario := range []string{"missing-profile", "missing-fragment", "early-version", "fragment-roots"} {
			t.Run(engine.name+"/"+scenario, func(t *testing.T) {
				state := t.TempDir()
				args, want, created := []string{"-source", "absent", "-batch"}, 3, true
				a, b := filepath.Join(state, "a"), filepath.Join(state, "b")
				switch scenario {
				case "missing-profile":
					args, want, created = append(args, "nonexistent-profile"), 1, false
				case "early-version":
					args, want, created = append(args, "-version"), 0, false
				case "fragment-roots":
					must(t, os.Mkdir(a, 0o700))
					must(t, os.Mkdir(b, 0o700))
					must(t, os.WriteFile(filepath.Join(a, "f"), []byte("from fragment"), 0o600))
					must(t, os.WriteFile(filepath.Join(state, "roots"), []byte("root = "+a+"\nroot = "+b+"\n"), 0o600))
					args, want = []string{"-source", "roots", "-batch"}, 0
				}
				out, code := runCLI(t, engine.bin, state, args)
				if code != want {
					t.Fatalf("exit %d want %d: %s", code, want, out)
				}
				_, err := os.Stat(filepath.Join(state, "default."+engine.ext))
				if (err == nil) != created {
					t.Fatalf("default profile creation = %v, want %t", err, created)
				}
				if scenario == "fragment-roots" {
					data, err := os.ReadFile(filepath.Join(b, "f"))
					must(t, err)
					if string(data) != "from fragment" {
						t.Fatalf("roots from fragment were ignored: %q", data)
					}
				}
			})
		}
	}
}
