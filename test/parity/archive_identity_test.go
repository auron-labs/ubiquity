package parity

import (
	"crypto/md5"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/state"
)

func legacyArchiveFixture(t *testing.T, dir, first, second string) (string, os.FileInfo) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "db", "ar*.db"))
	must(t, err)
	if len(paths) != 1 {
		t.Fatalf("expected one port archive, got %v", paths)
	}
	stored1, stored2, err := state.ReadRoots(paths[0])
	must(t, err)
	archive, err := state.Open(paths[0], false)
	must(t, err)
	must(t, archive.BindRoots(first, second, stored1, stored2))
	must(t, archive.Close())
	hash := sha256.Sum256([]byte(first + "\x00" + second))
	legacy := filepath.Join(dir, "db", fmt.Sprintf("ar%x.db", hash[:8]))
	must(t, os.Rename(paths[0], legacy))
	info, err := os.Stat(legacy)
	must(t, err)
	return paths[0], info
}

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
		for _, mode := range []string{"new-host", "empty-host", "profile-empty-host", "profile-default-host", "aliased-host", "last-alias-wins", "relocated-root", "reversed-relocated-root", "legacy-relocated-root", "legacy-reversed-relocated-root", "legacy-relocated-remote-root", "legacy-reversed-relocated-remote-root", "legacy-relocated-both-roots", "legacy-reversed-relocated-both-roots"} {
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
					var upgradedPath string
					var legacyInfo os.FileInfo
					if engine.name == "port" && strings.HasPrefix(mode, "legacy-") {
						upgradedPath, legacyInfo = legacyArchiveFixture(t, state, a, uri)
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
						flags = []string{"-clientHostName", "old-host", "-showarchive"}
						for side, root := range []*string{&a, &b} {
							if side == 0 && strings.Contains(mode, "remote-root") || side == 1 && !strings.Contains(mode, "remote-root") && !strings.Contains(mode, "both-roots") {
								continue
							}
							old := *root
							*root += "-moved"
							must(t, os.Rename(old, *root))
							for _, name := range oldNames {
								if strings.HasSuffix(name, "/"+old) {
									from := strings.TrimSuffix(name, old) + *root
									flags = append(flags, "-rootalias", from+" -> "+name)
								}
							}
							if side == 1 {
								uri = strings.TrimSuffix(uri, old) + *root
							}
						}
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
					if strings.Contains(mode, "reversed-") {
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
					if legacyInfo != nil {
						info, err := os.Stat(upgradedPath)
						must(t, err)
						if !os.SameFile(legacyInfo, info) {
							t.Fatal("canonical upgrade replaced the legacy database")
						}
						if restart := run(first, second, flags); !slices.Equal(archiveNames(restart), oldNames) {
							t.Fatal("restart changed archive identities")
						}
						checkFiles(t, []FileCheck{{Side: 1, Path: "f", Kind: "absent"}, {Side: 2, Path: "f", Kind: "absent"}}, a, b, state)
					}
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
				s := Scenario{Name: "invalid archive alias", Init: []FileOp{{Op: "write", Path: "f", Data: "base"}}, Steps: []Step{{Name: "reject invalid alias", Flags: []string{"-rootalias", value}, Expect: Expect{Code: 3, Items: new(0)}}}}
				if remote {
					RunSSH(t, s)
				} else {
					Run(t, s)
				}
			})
		}
	}
}
