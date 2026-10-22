package parity

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// Distinct unprivileged SSH users exercise both ownership translation and the
// failure to assign a UID the receiving user is not allowed to use.
func TestOwnershipSSH(t *testing.T) {
	if !sshAvail() {
		t.Skip("ssh -o BatchMode=yes localhost unavailable")
	}
	identity, err := exec.Command("ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", "replica@localhost", "id", "-u").Output()
	if err != nil {
		t.Fatalf("ownership fixture requires passwordless ssh replica@localhost: %v", err)
	}
	remoteUID, err := strconv.Atoi(strings.TrimSpace(string(identity)))
	must(t, err)
	if remoteUID == os.Getuid() {
		t.Fatal("ownership fixture requires a different SSH user UID")
	}
	for _, owner := range []string{"true", "false"} {
		for _, numeric := range []string{"true", "false"} {
			for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
				t.Run("owner-"+owner+"-numeric-"+numeric+"/"+engine.name, func(t *testing.T) {
					base := t.TempDir()
					must(t, os.Chmod(filepath.Dir(base), 0o755))
					must(t, os.Chmod(base, 0o755))
					a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
					for _, d := range []string{a, b, state} {
						must(t, os.MkdirAll(d, 0o755))
					}
					for _, d := range []string{b, filepath.Join(state, "remote-state"), filepath.Join(state, "remote-backup")} {
						must(t, os.MkdirAll(d, 0o777))
						must(t, os.Chmod(d, 0o777))
					}
					// Match root permissions so their properties don't add a conflict.
					must(t, os.Chmod(a, 0o777))
					// runOneSSH rewrites this wrapper while preserving its executable mode.
					must(t, os.WriteFile(filepath.Join(state, "remote-server"), nil, 0o755))
					applyOp(t, a, FileOp{Op: "write", Path: "f", Data: "ownership fixture"})
					out, code := runOneSSH(t, engine.bin, a, "ssh://replica@localhost//"+b, state, engine.bin, []string{"-owner=" + owner, "-numericids=" + numeric})
					want := 0
					if owner == "true" {
						want = 2
					}
					if code != want {
						t.Errorf("ownership sync exit=%d want=%d\n%s", code, want, out)
					}
					if owner == "false" {
						checkFiles(t, []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "ownership fixture"}}, a, b, state)
						var source, target unix.Stat_t
						must(t, unix.Stat(filepath.Join(a, "f"), &source))
						must(t, unix.Stat(filepath.Join(b, "f"), &target))
						if source.Uid == target.Uid {
							t.Error("fixture did not exercise distinct UIDs")
						}
						if int(target.Uid) != remoteUID {
							t.Errorf("destination UID=%d want SSH user UID=%d", target.Uid, remoteUID)
						}
					} else {
						checkFiles(t, []FileCheck{{Side: 2, Path: "f", Kind: "absent"}}, a, b, state)
					}
				})
			}
		}
	}
}
