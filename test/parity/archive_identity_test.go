package parity

import (
	"crypto/md5"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func archiveNames(output string) []string {
	var names []string
	for _, match := range regexp.MustCompile(`(?m)Archive name is ([^;]+);`).FindAllStringSubmatch(output, -1) {
		if !slices.Contains(names, match[1]) {
			names = append(names, match[1])
		}
	}
	slices.Sort(names)
	return names
}

func TestArchiveIdentityPreferences(t *testing.T) {
	for _, remote := range []bool{false, true} {
		transport := "local"
		if remote {
			transport = "ssh"
			if !sshAvail() {
				t.Fatal("archive identity parity requires SSH")
			}
		}
		for _, mode := range []string{"new-host", "empty-host", "profile-empty-host", "profile-default-host", "aliased-host", "last-alias-wins", "relocated-root", "reversed-relocated-root"} {
			for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
				t.Run(transport+"/"+mode+"/"+engine.name, func(t *testing.T) {
					base := t.TempDir()
					a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
					for _, dir := range []string{a, b, state} {
						must(t, os.MkdirAll(dir, 0o700))
					}
					applyOp(t, a, FileOp{Op: "write", Path: "f", Data: "base"})
					applyOp(t, a, FileOp{Op: "write", Path: "keep", Data: "keep"})
					uri := b
					if remote {
						uri = "ssh://localhost" + b
						if engine.name == "reference" {
							uri = "ssh://localhost//" + b
						}
					}
					run := func(first, second string, flags []string) string {
						t.Helper()
						var out string
						var code int
						if remote {
							out, code = runOneSSH(t, engine.bin, first, second, state, engine.bin, flags)
						} else {
							out, code = runOne(t, engine.bin, first, second, state, flags)
						}
						if code != 0 {
							t.Fatalf("exit=%d\n%s", code, out)
						}
						for _, match := range regexp.MustCompile(`(?m)Archive name is (.*); hashcode is ([0-9a-f]{32})`).FindAllStringSubmatch(out, -1) {
							if want := fmt.Sprintf("%x", md5.Sum([]byte(match[1]))); match[2] != want || !strings.HasSuffix(match[1], ";23") {
								t.Errorf("archive diagnostic=%q", match[0])
							}
						}
						return out
					}
					seed := run(a, uri, []string{"-clientHostName", "old-host", "-showarchive"})
					oldNames := archiveNames(seed)
					if len(oldNames) != 2 {
						t.Fatalf("expected both archive names: %v\n%s", oldNames, seed)
					}
					flags := []string{"-clientHostName", "new-host", "-showarchive"}
					fresh := mode == "new-host" || strings.Contains(mode, "empty-host") || mode == "profile-default-host"
					if mode == "empty-host" {
						flags[1] = ""
					}
					if strings.HasPrefix(mode, "profile-") {
						fixture := &ProfileFixture{Reference: "# defaults\n", Port: "// defaults\n"}
						if mode == "profile-empty-host" {
							fixture.Reference, fixture.Port = "clientHostName = \n", "clientHostName = \"\"\n"
						}
						prepareProfiles(t, fixture, a, b, state)
						flags = []string{"-showarchive"}
					}
					if strings.Contains(mode, "relocated") {
						oldA := a
						a += "-moved"
						must(t, os.Rename(oldA, a))
						flags = []string{"-clientHostName", "old-host", "-showarchive", "-rootalias", "//old-host/" + a + " -> //old-host/" + oldA}
					} else if !fresh {
						for _, name := range oldNames {
							if strings.HasPrefix(name, "//old-host/") {
								from := strings.Replace(name, "//old-host/", "//new-host/", 1)
								if mode == "last-alias-wins" {
									flags = append(flags, "-rootalias", from+" -> //wrong/unused")
								}
								flags = append(flags, "-rootalias", from+" -> "+name)
							}
						}
					}
					must(t, os.Remove(filepath.Join(a, "f")))
					first, second := a, uri
					if mode == "reversed-relocated-root" {
						first, second = second, first
					}
					out := run(first, second, flags)
					if got := archiveNames(out); !fresh && !slices.Equal(got, oldNames) {
						t.Errorf("aliased archive names=%v want %v", got, oldNames)
					}
					kind := "absent"
					if fresh {
						kind = "file"
						if slices.Equal(archiveNames(out), oldNames) {
							t.Error("client hostname did not change archive identities")
						}
					}
					checkFiles(t, []FileCheck{{Side: 1, Path: "f", Kind: kind, Data: "base"}, {Side: 2, Path: "f", Kind: kind, Data: "base"}}, a, b, state)
				})
			}
		}
	}
}

func TestArchiveAliasValidation(t *testing.T) {
	for _, remote := range []bool{false, true} {
		transport := "local"
		if remote {
			transport = "ssh"
		}
		for _, value := range []string{"broken", "//x/a->//y/a", "//x/a -> //y/a -> //z/a"} {
			t.Run(transport+"/"+value, func(t *testing.T) {
				s := Scenario{Name: "invalid archive alias", Init: []FileOp{{Op: "write", Path: "f", Data: "base"}}, Steps: []Step{{Name: "reject invalid alias", Flags: []string{"-rootalias", value}, Expect: Expect{Code: 3, Items: decisionCount(0)}}}}
				if remote {
					RunSSH(t, s)
				} else {
					Run(t, s)
				}
			})
		}
	}
}
