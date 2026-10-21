package replica

import (
	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"os"
	"path/filepath"
	"testing"
)

func TestSetPropsPreservesUnixSpecialBitsAfterOwnership(t *testing.T) {
	for _, test := range []struct {
		name string
		dir  bool
		bits uint32
	}{{"sticky", true, 01777}, {"setuid", false, 04755}, {"setgid", false, 02755}} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			p := filepath.Join(root, "entry")
			var err error
			if test.dir {
				err = os.Mkdir(p, 0700)
			} else {
				err = os.WriteFile(p, []byte("content"), 0600)
			}
			if err != nil {
				t.Fatal(err)
			}
			target := &Local{RootPath: root}
			post, err := target.SetProps(p, core.Props{Perm: test.bits, Uid: os.Getuid(), Gid: os.Getgid()}, &PropOpts{PS: scan.PropsSync{PermMask: 07777, Owner: true, Group: true}})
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
