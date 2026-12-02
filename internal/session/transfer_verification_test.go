package session

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/terminal"
	"github.com/aaronflorey/unison-rs/internal/trace"
)

// prepareRun plans a batch run of a and b as Run does, leaving its items
// ready to propagate; tests may substitute the run's targets.
func prepareRun(t *testing.T, a, b, st string, extra map[string]string) (*syncRun, []core.ReconItem) {
	t.Helper()
	ov := prefs.CliOverrides{"batch": {"true"}, "rsync": {"false"}}
	for k, v := range extra {
		ov[k] = []string{v}
	}
	logger := trace.New(st, io.Discard)
	t.Cleanup(logger.Close)
	ctx := trace.WithLogger(context.Background(), logger)
	s, err := Load(ctx, st, []string{a, b}, ov)
	if err != nil {
		t.Fatal(err)
	}
	t1, t2, err := s.Connect(ctx, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	arch, _, err := openArchive(s, t1, t2, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { arch.Close() })
	archives, _, err := arch.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	opt := s.ScanOptions()
	opt.ScanStart, opt.TrackRoot, opt.AllowMissingRoot = time.Now(), true, true
	s.Prop.Scan = opt
	ui := terminal.NewInput(strings.NewReader(""))
	ui.Open(ctx, io.Discard, false)
	r := &syncRun{Settings: s, targets: [2]replica.Target{t1, t2}, arch: arch, ui: ui, out: io.Discard}
	planned, err := r.plan(ctx, opt, archives)
	if err != nil {
		t.Fatal(err)
	}
	return r, planned.recon.Items
}

// archivePath is the archive a run of a and b uses.
func archivePath(t *testing.T, st, a, b string) string {
	t.Helper()
	s, err := Load(context.Background(), st, []string{a, b}, prefs.CliOverrides{"batch": {"true"}})
	if err != nil {
		t.Fatal(err)
	}
	t1, t2, err := s.Connect(context.Background(), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer t1.Close()
	defer t2.Close()
	names, err := ArchiveNames(s, t1, t2)
	if err != nil {
		t.Fatal(err)
	}
	path, _, err := LocateArchive(s, names)
	if err != nil {
		t.Fatal(err)
	}
	return path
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

func (r *reviewRacingLocal) ReadFileAt(abs string, _ int64) (io.ReadCloser, error) {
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
	if code, out := runSync(t, ra, rb, st, map[string]string{"rsync": "false"}); code != 0 {
		t.Fatalf("seed %d: %s", code, out)
	}
	writeFile(t, filepath.Join(ra, "f"), "intended source")
	run, items := prepareRun(t, ra, rb, st, nil)
	if len(items) != 1 {
		t.Fatalf("items %+v", items)
	}
	run.targets[0] = &reviewRacingLocal{run.targets[0].(*replica.Local), filepath.Join(ra, "f"), "intended source"}
	r := run.propagateItem(context.Background(), items[0])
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
