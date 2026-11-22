package session

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/recon"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/state"
)

func preparePropagation(t *testing.T, ra, rb, st string) (*Settings, *replica.Local, *replica.Local, map[string]*scan.Info, map[string]*scan.Info, *state.Archive, []core.ReconItem) {
	t.Helper()
	s, err := Load(context.Background(), st, []string{ra, rb}, prefs.CliOverrides{"batch": {"true"}, "rsync": {"false"}})
	if err != nil {
		t.Fatal(err)
	}
	a, b := &replica.Local{RootPath: ra}, &replica.Local{RootPath: rb}
	opt := &scan.Options{Perms: s.PS.PermMask}
	sa, ea, _ := a.Tree(nil, opt)
	sb, eb, _ := b.Tree(nil, opt)
	arch, err := state.Open(ArchivePath(st, ra, rb))
	if err != nil {
		t.Fatal(err)
	}
	ar1, _ := arch.Load(1)
	ar2, _ := arch.Load(2)
	d1 := scan.Detect(ra, nil, sa, ea, ar1, s.Fastcheck, time.Now(), opt, s.PS)
	d2 := scan.Detect(rb, nil, sb, eb, ar2, s.Fastcheck, time.Now(), opt, s.PS)
	return s, a, b, sa, sb, arch, recon.Reconcile(d1.Updates, d2.Updates, s.Recon).Items
}

type reviewRacingLocal struct {
	*replica.Local
	path     string
	original string
}
type reviewRestoreReader struct {
	io.ReadCloser
	path, original string
}

func (r reviewRestoreReader) Close() error {
	err := r.ReadCloser.Close()
	_ = os.WriteFile(r.path, []byte(r.original), 0o600)
	return err
}

func (r *reviewRacingLocal) ReadFile(abs string) (io.ReadCloser, error) {
	_ = os.WriteFile(abs, []byte("racing source data"), 0o600)
	f, e := os.Open(abs)
	if e != nil {
		return nil, e
	}
	return reviewRestoreReader{f, abs, r.original}, nil
}

func TestTransferRejectsSourceChangedDuringRead(t *testing.T) {
	ra, rb, st := setup(t)
	writeFile(t, filepath.Join(ra, "f"), "base")
	runSync(t, ra, rb, st, map[string]string{"rsync": "false"})
	writeFile(t, filepath.Join(ra, "f"), "intended source")
	s, a, b, sa, sb, arch, items := preparePropagation(t, ra, rb, st)
	if len(items) != 1 {
		t.Fatalf("items %+v", items)
	}
	raced := &reviewRacingLocal{a, filepath.Join(ra, "f"), "intended source"}
	r := propagateItem(context.Background(), s, raced, b, items[0], sa, sb, arch)
	arch.Close()
	if r.Err == nil {
		t.Fatal("unverified raced contents were accepted")
	}
	if got := readFile(t, filepath.Join(rb, "f")); got != "base" {
		t.Fatalf("failed transfer replaced destination: %q", got)
	}
	code, out := runSync(t, ra, rb, st, map[string]string{"rsync": "false"})
	if code != 0 {
		t.Fatalf("recovery %d: %s", code, out)
	}
	if got := readFile(t, filepath.Join(rb, "f")); got != "intended source" {
		t.Fatalf("recovery content %q", got)
	}
}
