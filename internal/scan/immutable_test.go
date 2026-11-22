package scan

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/pred"
	"github.com/aaronflorey/unison-rs/internal/state"
)

func TestImmutableRetainsArchiveWithoutHashing(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "d/sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"d/f", "d/sub/g", "d/deleted"} {
		if err := os.WriteFile(filepath.Join(root, p), []byte("original"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	opt := &Options{Perms: 0o777}
	snap, errs, err := Tree(root, nil, opt)
	if err != nil || len(errs) != 0 {
		t.Fatalf("scan: %v %v", err, errs)
	}
	Detect(root, nil, snap, errs, map[string]*state.Entry{}, false, time.Now(), opt, PropsSync{PermMask: 0o777})
	arch := map[string]*state.Entry{}
	for p, inf := range snap {
		arch[p] = &state.Entry{Path: p, Typ: inf.Typ, Desc: inf.Desc, Fp: inf.Fp, Link: inf.Link}
	}
	for _, p := range []string{"d/f", "d/sub/g", "d/sub/new", "d/new"} {
		if err := os.WriteFile(filepath.Join(root, p), []byte("changed"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(filepath.Join(root, "d/deleted")); err != nil {
		t.Fatal(err)
	}
	opt.Immutable, err = pred.NewMatcher([]string{"Path d"}, false)
	if err != nil {
		t.Fatal(err)
	}
	snap, errs, err = Tree(root, nil, opt)
	if err != nil || len(errs) != 0 {
		t.Fatalf("scan: %v %v", err, errs)
	}
	var hashed []string
	opt.Fingerprint = func(abs string) (core.Fingerprint, error) { hashed = append(hashed, abs); return Fingerprint(abs) }
	r := Detect(root, nil, snap, errs, arch, false, time.Now(), opt, PropsSync{PermMask: 0o777})
	if len(hashed) != 1 || hashed[0] != filepath.Join(root, "d/new") {
		t.Fatalf("hashed immutable contents: %q", hashed)
	}
	for _, p := range []string{"d/f", "d/sub", "d/sub/g", "d/sub/new"} {
		if r.Updates[p] != nil || r.ArchFix[p] != nil {
			t.Errorf("immutable version changed: %s", p)
		}
	}
	if r.Updates["d/new"] == nil || r.Updates["d/deleted"] == nil {
		t.Fatal("lost additions or deletions")
	}
	if snap["d/f"].Fp != arch["d/f"].Fp {
		t.Fatal("lost archived fingerprint")
	}
	if arch["d/f"].Desc.Size != int64(len("original")) {
		t.Fatal("mutated archive input")
	}
}
