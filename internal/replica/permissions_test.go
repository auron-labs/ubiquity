package replica

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/scan"
)

func TestSetPropsPreservesUnixSpecialBitsAfterOwnership(t *testing.T) {
	for _, test := range []struct {
		name string
		dir  bool
		bits uint32
	}{{"sticky", true, 0o1777}, {"setuid", false, 0o4755}, {"setgid", false, 0o2755}} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			p := filepath.Join(root, "entry")
			var err error
			if test.dir {
				err = os.Mkdir(p, 0o700)
			} else {
				err = os.WriteFile(p, []byte("content"), 0o600)
			}
			if err != nil {
				t.Fatal(err)
			}
			target := &Local{RootPath: root}
			post, err := target.SetProps(p, core.Props{Perm: test.bits, Uid: os.Getuid(), Gid: os.Getgid()}, &PropOpts{PS: scan.PropsSync{PermMask: 0o7777, Owner: true, Group: true}})
			if err != nil {
				t.Fatal(err)
			}
			if post.Desc.Perm != test.bits {
				t.Fatalf("permissions %o, want %o", post.Desc.Perm, test.bits)
			}
		})
	}
}

func TestWireInfoPreservesFollowedTarget(t *testing.T) {
	original := &scan.Info{Typ: core.File, ResolvedPath: "/outside/root/target"}
	decoded := InfoFromWire(InfoToWire(original))
	if decoded.ResolvedPath != original.ResolvedPath {
		t.Fatalf("followed target lost on wire: %+v", decoded)
	}
}
