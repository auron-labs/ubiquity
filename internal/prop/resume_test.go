package prop

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/server"
	"github.com/aaronflorey/unison-rs/internal/trace"
)

func TestMain(m *testing.M) {
	// dialServer runs this test binary as the ssh command; it then serves -server.
	if os.Args[len(os.Args)-1] == "-server" {
		os.Exit(server.Run(os.Stdin, os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

// measuredRemote is an ssh:// replica that records its file reads.
type measuredRemote struct {
	replica.Target
	reads  int
	offset int64
}

func dialServer(t *testing.T) *measuredRemote {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root, err := replica.ParseRoot("ssh://fixture/" + t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	target, err := replica.Open(context.Background(), root, replica.SSHOptions{SSHCmd: exe, ServerCmd: "unison"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = target.Close() })
	return &measuredRemote{Target: target}
}

func (r *measuredRemote) ReadFileAt(abs string, offset int64) (io.ReadCloser, error) {
	r.reads++
	r.offset = offset
	return r.Target.ReadFileAt(abs, offset)
}

func TestBuiltinResumeVerifiesPrefix(t *testing.T) {
	contents := strings.Repeat(".", 1024*1024+32)
	for _, mode := range []string{"valid", "corrupt", "small", "complete", "corrupt-complete"} {
		t.Run(mode, func(t *testing.T) {
			src := dialServer(t)
			dst := &replica.Local{RootPath: t.TempDir()}
			source, final := src.Abs("f"), dst.Abs("f")
			if err := os.WriteFile(source, []byte(contents), 0o644); err != nil {
				t.Fatal(err)
			}
			info, err := src.Lstat(source)
			if err != nil {
				t.Fatal(err)
			}
			info.Fp, err = src.Fingerprint(source)
			if err != nil {
				t.Fatal(err)
			}
			prefix := contents[:1024*1024+1]
			switch mode {
			case "corrupt":
				prefix = "x" + prefix[1:]
			case "small":
				prefix = prefix[:10]
			case "complete":
				prefix = contents
			case "corrupt-complete":
				prefix = "x" + contents[1:]
			}
			partial := replica.PartialName(dst, final)
			if err := os.WriteFile(partial, []byte(prefix), 0o600); err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			logger := trace.New(t.TempDir(), &output)
			defer logger.Close()
			logger.Configure(trace.Config{Debug: []string{"copy"}})
			options := &Options{CopyThreshold: -1, Context: trace.WithLogger(context.Background(), logger), PS: core.PropsSync{PermMask: 0o1777}}
			if _, err := CopyFile(src, dst, source, final, info, options, nil); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(final)
			if err != nil || string(got) != contents {
				t.Fatalf("final file corrupt: %v", err)
			}
			switch {
			case mode == "valid":
				if src.reads != 1 || src.offset != int64(len(prefix)) || !strings.Contains(output.String(), "bytes previously transferred") {
					t.Fatalf("verified prefix retransferred: reads=%d offset=%d log=%s", src.reads, src.offset, &output)
				}
			case mode == "complete":
				if src.reads != 0 || src.offset != 0 {
					t.Fatal("complete verified transfer retransferred")
				}
			case src.reads != 1 || src.offset != 0 || strings.Contains(output.String(), "bytes previously transferred"):
				t.Fatalf("invalid prefix reused: reads=%d offset=%d log=%s", src.reads, src.offset, &output)
			}
			entries, err := os.ReadDir(filepath.Dir(final))
			if err != nil || len(entries) != 1 || entries[0].Name() != "f" {
				t.Fatalf("partial not cleaned after commit: %v %v", entries, err)
			}
		})
	}
}

func TestExternalCopyRetainsPartialAndSelectsResumeProgram(t *testing.T) {
	src := dialServer(t)
	dst := &replica.Local{RootPath: t.TempDir()}
	source, final := src.Abs("f"), dst.Abs("f")
	contents := strings.Repeat(".", 1024*1024+32)
	if err := os.WriteFile(source, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := src.Lstat(source)
	if err != nil {
		t.Fatal(err)
	}
	info.Fp, err = src.Fingerprint(source)
	if err != nil {
		t.Fatal(err)
	}
	programDir := t.TempDir()
	interrupt, resume := filepath.Join(programDir, "interrupt"), filepath.Join(programDir, "resume")
	for path, script := range map[string]string{
		interrupt: "#!/bin/sh\nhead -c 1048577 \"${1#fixture:}\" > \"$2\"\nexit 1\n",
		resume:    "#!/bin/sh\nset -eu\nprintf resumed > \"$0.started\"\ncp \"${1#fixture:}\" \"$2\"\nexit 9\n",
	} {
		if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	options := &Options{CopyProg: interrupt, CopyProgRest: resume, CopyThreshold: 0, PS: core.PropsSync{PermMask: 0o1777}}
	if _, err := CopyFile(src, dst, source, final, info, options, nil); err == nil {
		t.Fatal("incomplete external transfer accepted")
	}
	if _, err := os.Stat(final); !os.IsNotExist(err) {
		t.Fatalf("failed transfer replaced final path: %v", err)
	}
	partial := replica.PartialName(dst, final)
	if got, err := os.ReadFile(partial); err != nil || string(got) != contents[:1048577] {
		t.Fatalf("external partial lost: length=%d %v", len(got), err)
	}
	if _, err := CopyFile(src, dst, source, final, info, options, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(resume + ".started"); err != nil || string(got) != "resumed" {
		t.Fatalf("resume program not used: %q %v", got, err)
	}
	if got, err := os.ReadFile(final); err != nil || string(got) != contents {
		t.Fatalf("external final contents wrong: length=%d %v", len(got), err)
	}
	if _, err := os.Stat(partial); !os.IsNotExist(err) {
		t.Fatalf("completed partial not removed: %v", err)
	}
	// A successful exit and correct length cannot authorize different bytes.
	corrupt := filepath.Join(programDir, "corrupt")
	if err := os.WriteFile(corrupt, []byte("#!/bin/sh\nhead -c 1048608 /dev/zero > \"$2\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	options.CopyProg = corrupt
	badFinal := dst.Abs("bad")
	if _, err := CopyFile(src, dst, source, badFinal, info, options, nil); err == nil {
		t.Fatal("successful external program installed corrupt bytes")
	}
	if _, err := os.Stat(badFinal); !os.IsNotExist(err) {
		t.Fatalf("corrupt transfer replaced final path: %v", err)
	}
	options.CopyThreshold = -1
	if _, err := CopyFile(src, dst, source, badFinal, info, options, nil); err != nil {
		t.Fatalf("built-in retry did not reject and replace corrupt staging: %v", err)
	}
	if got, err := os.ReadFile(badFinal); err != nil || string(got) != contents {
		t.Fatalf("retry after corruption: length=%d %v", len(got), err)
	}
}
