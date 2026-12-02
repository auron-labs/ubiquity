package scan

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
)

func TestScannedIdentityPolicy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, numeric := range []bool{false, true} {
		inf, err := StatFor(path, &Options{PS: core.PropsSync{Owner: true, Group: true, NumericIDs: numeric}})
		if err != nil {
			t.Fatal(err)
		}
		owner, group := "", ""
		if !numeric {
			owner, group = core.IdentityName(os.Getuid(), false), core.IdentityName(os.Getgid(), true)
		}
		if inf.Desc.Uid != os.Getuid() || inf.Desc.Gid != os.Getgid() || inf.Desc.UidName != owner || inf.Desc.GidName != group {
			t.Fatalf("numeric %v: %+v", numeric, inf.Desc)
		}
	}
	inf, err := StatFor(path, &Options{})
	if err != nil {
		t.Fatal(err)
	}
	if inf.Desc.Uid != -1 || inf.Desc.Gid != -1 || inf.Desc.UidName != "" || inf.Desc.GidName != "" {
		t.Fatalf("ignored identities observed: %+v", inf.Desc)
	}
	a, b := core.Props{Uid: 1000, UidName: "alice", Gid: 1000, GidName: "staff"}, core.Props{Uid: 1001, UidName: "alice", Gid: 1001, GidName: "staff"}
	ps := core.PropsSync{Owner: true, Group: true}
	if !ps.Similar(a, b) {
		t.Fatal("same names differed across numeric namespaces")
	}
	b.UidName = "bob"
	if ps.Similar(a, b) {
		t.Fatal("different names matched")
	}
	ps = core.PropsSync{}
	if !ps.Similar(a, b) {
		t.Fatal("disabled identities affected comparison")
	}
	if stripped := ps.StripIdentities(a); stripped.Uid != -1 || stripped.Gid != -1 || stripped.UidName != "" || stripped.GidName != "" {
		t.Fatal(stripped)
	}
	ps = core.PropsSync{Owner: true, Group: true, NumericIDs: true}
	if stripped := ps.StripIdentities(a); stripped.Uid != a.Uid || stripped.Gid != a.Gid || stripped.UidName != "" || stripped.GidName != "" {
		t.Fatal(stripped)
	}
}
