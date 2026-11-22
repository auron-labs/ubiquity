package parity

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestDirectoryRootLifecycle(t *testing.T) {
	for _, remote := range []bool{false, true} {
		for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
			for _, scenario := range []string{"empty", "contents", "perms-zero", "both-absent", "lost-guarded", "lost-allowed", "physical-parent", "physical-dotdot", "missing-parent", "denied-parent", "root-conflict"} {
				t.Run(fmt.Sprintf("ssh=%t/%s/%s", remote, engine.name, scenario), func(t *testing.T) {
					base := t.TempDir()
					a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
					for _, dir := range []string{a, b, state} {
						must(t, os.Mkdir(dir, 0o700))
					}
					flags := []string{}
					if scenario == "perms-zero" {
						flags = append(flags, "-perms", "0")
					}
					run := func(want int) {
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
					}
					if scenario == "root-conflict" {
						must(t, os.Chmod(b, 0o755))
						run(1)
						for _, root := range []string{a, b} {
							info, err := os.Stat(root)
							must(t, err)
							want := os.FileMode(0o700)
							if root == b {
								want = 0o755
							}
							if info.Mode().Perm() != want {
								t.Fatalf("unresolved root properties changed: %o", info.Mode().Perm())
							}
						}
						return
					}
					if scenario != "empty" && scenario != "both-absent" {
						must(t, os.WriteFile(filepath.Join(a, "f"), []byte("payload"), 0o600))
					}
					if scenario == "lost-guarded" || scenario == "lost-allowed" {
						run(0)
						must(t, os.RemoveAll(b))
						if scenario == "lost-guarded" {
							run(3)
							data, err := os.ReadFile(filepath.Join(a, "f"))
							must(t, err)
							if string(data) != "payload" {
								t.Fatal("root-loss guard changed surviving data")
							}
						} else {
							flags = append(flags, "-confirmbigdel=false")
							run(0)
							if _, err := os.Stat(a); !os.IsNotExist(err) {
								t.Fatalf("root deletion was not propagated: %v", err)
							}
						}
						return
					}
					must(t, os.Remove(b))
					if scenario == "both-absent" {
						must(t, os.Remove(a))
						run(0)
						for _, root := range []string{a, b} {
							if _, err := os.Stat(root); !os.IsNotExist(err) {
								t.Fatalf("absent root was created: %v", err)
							}
						}
						return
					}
					physical := b
					switch scenario {
					case "physical-parent", "physical-dotdot":
						inside := filepath.Join(base, "real", "inside")
						must(t, os.MkdirAll(inside, 0o700))
						must(t, os.Symlink("real/inside", filepath.Join(base, "link")))
						b = base + "/link/new"
						physical = filepath.Join(inside, "new")
						if scenario == "physical-dotdot" {
							b = base + "/link/../new"
							physical = filepath.Join(base, "real", "new")
						}
					case "missing-parent":
						b += "/child"
						run(3)
						return
					case "denied-parent":
						must(t, os.Mkdir(b, 0o000))
						defer func() { _ = os.Chmod(b, 0o700) }()
						b += "/child"
						run(3)
						return
					}
					must(t, os.Chmod(a, 0o701))
					run(0)
					info, err := os.Stat(physical)
					must(t, err)
					want := os.FileMode(0o701)
					if scenario == "perms-zero" {
						want = 0o755
					}
					if !info.IsDir() || info.Mode().Perm() != want {
						t.Fatalf("new root mode = %v, want directory %o", info.Mode(), want)
					}
					if scenario != "empty" {
						data, err := os.ReadFile(filepath.Join(physical, "f"))
						must(t, err)
						if string(data) != "payload" {
							t.Fatal("new root lost source contents")
						}
					}
					run(0)
				})
			}
		}
	}
}
