package parity

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// nss_wrapper changes server account lookup only; SSH credentials and chown
// permissions remain those of the real unprivileged replica user.
func TestIdentityNamespacesSSH(t *testing.T) {
	libs, err := filepath.Glob("/usr/lib/*/libnss_wrapper.so")
	must(t, err)
	if len(libs) != 1 {
		t.Fatalf("one libnss_wrapper required, got %v", libs)
	}
	identity, err := exec.Command("ssh", "-o", "BatchMode=yes", "replica@localhost", "id", "-u").Output()
	must(t, err)
	uid, err := strconv.Atoi(strings.TrimSpace(string(identity)))
	must(t, err)
	identity, err = exec.Command("ssh", "-o", "BatchMode=yes", "replica@localhost", "id", "-g").Output()
	must(t, err)
	gid, err := strconv.Atoi(strings.TrimSpace(string(identity)))
	must(t, err)
	if uid == os.Getuid() || gid == os.Getgid() {
		t.Fatal("fixture requires distinct real IDs")
	}
	for _, property := range []string{"owner", "group", "directory-owner", "directory-group"} {
		for _, numeric := range []string{"default", "false", "true"} {
			for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
				t.Run(property+"/"+numeric+"/"+engine.name, func(t *testing.T) {
					base := t.TempDir()
					must(t, os.Chmod(filepath.Dir(base), 0755))
					must(t, os.Chmod(base, 0755))
					a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
					for _, dir := range []string{a, b, state, filepath.Join(state, "remote-state"), filepath.Join(state, "remote-backup")} {
						must(t, os.MkdirAll(dir, 0777))
						must(t, os.Chmod(dir, 0777))
					}
					passwd, group := filepath.Join(base, "passwd"), filepath.Join(base, "group")
					must(t, os.WriteFile(passwd, []byte(fmt.Sprintf("root:x:0:0:root:/root:/bin/sh\nparity:x:%d:%d:parity:/home/replica:/bin/sh\n", uid, gid)), 0644))
					must(t, os.WriteFile(group, []byte(fmt.Sprintf("root:x:0:\nparity:x:%d:\n", gid)), 0644))
					quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
					t.Cleanup(func() {
						dir := quote(filepath.Join(b, "d"))
						out, err := exec.Command("ssh", "-o", "BatchMode=yes", "replica@localhost", "if [ -d "+dir+" ]; then chmod -R a+rwX -- "+dir+"; fi").CombinedOutput()
						if err != nil {
							t.Errorf("remote fixture cleanup: %v: %s", err, out)
						}
					})
					server := filepath.Join(base, "namespaced-server")
					program := "#!/bin/sh\nexport LD_PRELOAD=" + quote(libs[0]) + "\nexport NSS_WRAPPER_PASSWD=" + quote(passwd) + "\nexport NSS_WRAPPER_GROUP=" + quote(group) + "\nexec " + quote(engine.bin) + " \"$@\"\n"
					must(t, os.WriteFile(server, []byte(program), 0755))
					must(t, os.WriteFile(filepath.Join(state, "remote-server"), nil, 0755))
					selection, relative := "f", "f"
					preference := strings.TrimPrefix(property, "directory-")
					if preference != property {
						selection, relative = "d", "d/f"
						must(t, os.Mkdir(filepath.Join(a, "d"), 0755))
					}
					must(t, os.WriteFile(filepath.Join(a, relative), []byte("names cross numeric namespaces"), 0644))
					flags := []string{"-path", selection, "-" + preference + "=true"}
					if numeric != "default" {
						flags = append(flags, "-numericids="+numeric)
					}
					want := 0
					if numeric == "true" {
						want = 2
					}
					for round := 0; round < 2; round++ {
						out, code := runOneSSH(t, engine.bin, a, "ssh://replica@localhost//"+b, state, server, flags)
						if code != want {
							t.Fatalf("round %d exit %d want %d: %s", round, code, want, out)
						}
					}
					if want == 0 {
						checkFiles(t, []FileCheck{{Side: 2, Path: relative, Kind: "file", Data: "names cross numeric namespaces"}}, a, b, state)
						var stat unix.Stat_t
						must(t, unix.Stat(filepath.Join(b, relative), &stat))
						if int(stat.Uid) != uid || int(stat.Gid) != gid {
							t.Fatalf("destination IDs %d:%d want %d:%d", stat.Uid, stat.Gid, uid, gid)
						}
					} else if _, err := os.Stat(filepath.Join(b, relative)); !os.IsNotExist(err) {
						t.Fatalf("failed numeric ownership installed file: %v", err)
					}
				})
			}
		}
	}
}
