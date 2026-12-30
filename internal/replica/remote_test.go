package replica_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/pred"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/server"
)

func TestMain(m *testing.M) {
	// dialServer runs this test binary as the ssh command; it then serves -server.
	if os.Args[len(os.Args)-1] == "-server" {
		os.Exit(server.Run(os.Stdin, os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

func dialServer(t *testing.T, root string) replica.Target {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	r, err := replica.ParseRoot("ssh://fixture/" + root)
	if err != nil {
		t.Fatal(err)
	}
	target, err := replica.Open(context.Background(), r, replica.SSHOptions{SSHCmd: exe, ServerCmd: "unison"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = target.Close() })
	return target
}

func TestRemoteRawFilenameBytes(t *testing.T) {
	root := t.TempDir()
	name, link := "\xff\xfename", "\x80target"
	writeFile(t, filepath.Join(root, name), "data")
	if err := os.Symlink(link, filepath.Join(root, "l\xc3")); err != nil {
		t.Fatal(err)
	}
	target := dialServer(t, root)
	infos, errs, err := target.Tree(nil, &scan.Options{})
	if err != nil || len(errs) != 0 {
		t.Fatal(err, errs)
	}
	if infos[name] == nil || infos[name].Desc.Size != 4 || infos["l\xc3"] == nil || infos["l\xc3"].Link != link {
		t.Fatalf("raw names changed on the wire: %v", infos)
	}
	fp, err := target.Fingerprint(target.Abs(name))
	if err != nil || fp != sha256.Sum256([]byte("data")) {
		t.Fatalf("fingerprint %x %v", fp, err)
	}
}

func TestRemoteScanOptionsAndEmptyResults(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "d/skip"), "x")
	writeFile(t, filepath.Join(root, "d/keep"), "x")
	ignore, err := pred.NewMatcher([]string{"Path d/skip"}, core.CaseSensitive)
	if err != nil {
		t.Fatal(err)
	}
	opts := &scan.Options{
		PS:          core.PropsSync{Owner: true, Group: true, NumericIDs: true, Times: true, PermMask: 0o777},
		Ignore:      ignore,
		IgnoreSpecs: []string{"Path d/skip"},
	}
	target := dialServer(t, root)
	infos, _, err := target.Tree([]string{"d"}, opts)
	if err != nil {
		t.Fatal(err)
	}
	keep := infos["d/keep"]
	if infos["d/skip"] != nil || keep == nil || keep.Desc.Uid != os.Getuid() || !keep.Desc.TimeSynced || keep.PermMask != 0o777 {
		t.Fatalf("scan options lost: %v", infos)
	}
	// gob drops empty maps; an empty scan must still be a writable map.
	infos, errs, err := target.Tree([]string{"d/skip"}, opts)
	if err != nil || infos == nil || len(infos) != 0 || errs == nil {
		t.Fatalf("empty scan: %v %v %v", infos, errs, err)
	}
	infos["added"] = &scan.Info{}
}

func TestRemoteLargeFileCrossesFrames(t *testing.T) {
	root := t.TempDir()
	data := make([]byte, 2*replica.WireChunk+17)
	for i := range data {
		data[i] = byte(rand.N(256))
	}
	target := dialServer(t, root)
	tmp, err := target.WriteTemp(target.Abs("f"), bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(tmp); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("pushed %d bytes, %v", len(got), err)
	}
	reader, err := target.ReadFileAt(tmp, replica.WireChunk+3)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(reader)
	if err != nil || !bytes.Equal(got, data[replica.WireChunk+3:]) {
		t.Fatalf("pulled %d bytes, %v", len(got), err)
	}
	if fp, err := target.FingerprintPrefix(tmp, replica.WireChunk); err != nil || fp != sha256.Sum256(data[:replica.WireChunk]) {
		t.Fatalf("prefix fingerprint %x %v", fp, err)
	}
}

type failingReader struct{ err error }

func (r failingReader) Read(p []byte) (int, error) { return copy(p, "partial"), r.err }

func TestRemoteWriteReportsSourceError(t *testing.T) {
	root := t.TempDir()
	target := dialServer(t, root)
	source := errors.New("source vanished")
	if _, err := target.WriteTemp(target.Abs("f"), failingReader{source}); !errors.Is(err, source) {
		t.Fatalf("source failure replaced by %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("aborted transfer left %v %v", entries, err)
	}
	if _, err := target.Lstat(target.Abs("missing")); !os.IsNotExist(err) {
		t.Fatalf("connection unusable after abort or ENOENT lost: %v", err)
	}
	if _, err := target.ReadFileAt(target.Abs("missing"), 0); !os.IsNotExist(err) {
		t.Fatalf("remote ENOENT not recognized: %v", err)
	}
}

func TestEarlyStreamCloseReleasesConnection(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "f"), strings.Repeat("x", 3*replica.WireChunk))
	target := dialServer(t, root)
	reader, err := target.ReadFileAt(target.Abs("f"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reader.Read(make([]byte, 10)); err != nil {
		t.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		if _, err := target.Lstat(target.Abs("f")); err == nil {
			done <- errors.New("closed connection accepted request")
			return
		}
		done <- target.Close()
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("early reader Close retained the connection mutex")
	}
}
