package scan

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/state"
)

func TestUnsafeNewFilesAndArchivedPseudoLifecycle(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"new", "old"} {
		p := filepath.Join(root, name)
		if err := os.WriteFile(p, []byte("same"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, time.Unix(1000, 0), time.Unix(1000, 0)); err != nil {
			t.Fatal(err)
		}
	}
	opt := &Options{UnsafeNewFiles: true}
	read := func(paths ...string) map[string]*Info {
		snap, errs, err := Tree(root, paths, opt)
		if err != nil || len(errs) != 0 {
			t.Fatalf("scan: %v %v", err, errs)
		}
		return snap
	}
	snap := read()
	realFp, err := Fingerprint(filepath.Join(root, "old"))
	if err != nil {
		t.Fatal(err)
	}
	sk, sv := StampFor(snap["old"], opt)
	arch := map[string]*state.Entry{"old": {Typ: core.File, Desc: snap["old"].Desc, Fp: realFp, StampKind: sk, StampVal: sv}}
	var hashed []string
	opt.Fingerprint = func(abs string) (core.Fingerprint, error) {
		hashed = append(hashed, filepath.Base(abs))
		return Fingerprint(abs)
	}
	r := Detect(root, nil, snap, nil, arch, false, time.Now(), opt, PropsSync{})
	if len(hashed) != 1 || hashed[0] != "old" {
		t.Fatalf("wrong files hashed: %v", hashed)
	}
	if !snap["new"].Pseudo || !r.Updates["new"].New.Pseudo {
		t.Fatal("new file did not receive a typed pseudo-fingerprint")
	}
	key := core.PseudoFingerprint("new", 4)
	if snap["new"].Fp != key || key == core.PseudoFingerprint("different", 4) || key == core.PseudoFingerprint("new", 5) {
		t.Fatal("pseudo identity must use exact relative path and length")
	}
	sk, sv = StampFor(snap["new"], opt)
	arch = map[string]*state.Entry{"new": {Typ: core.File, Desc: snap["new"].Desc, Fp: key, Pseudo: true, StampKind: sk, StampVal: sv}}
	opt.UnsafeNewFiles = false
	hashed = nil
	snap = read("new")
	r = Detect(root, []string{"new"}, snap, nil, arch, true, time.Now(), opt, PropsSync{})
	if r.Updates["new"] != nil || !snap["new"].Pseudo || len(hashed) != 0 {
		t.Fatal("turning the flag off must preserve an unchanged archived pseudo-version")
	}
	if err := os.Chtimes(filepath.Join(root, "new"), time.Unix(2000, 0), time.Unix(2000, 0)); err != nil {
		t.Fatal(err)
	}
	snap = read("new")
	r = Detect(root, []string{"new"}, snap, nil, arch, true, time.Now(), opt, PropsSync{})
	if r.Updates["new"] == nil || r.Updates["new"].New.Change != core.ContentsUpdated || snap["new"].Pseudo || snap["new"].Fp != realFp {
		t.Fatal("touching a pseudo-version must produce a real content update even when bytes are unchanged")
	}
}
