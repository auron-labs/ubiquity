package prop

import (
	"io"
	"os"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/xattr"
	"golang.org/x/sys/unix"
)

type attrChangingSource struct {
	*replica.Local
	change func()
}

func (s *attrChangingSource) ReadFileAt(path string, offset int64) (io.ReadCloser, error) {
	s.change()
	return s.Local.ReadFileAt(path, offset)
}

func TestCopyRejectsConcurrentXattrChanges(t *testing.T) {
	for _, side := range []string{"source", "destination"} {
		t.Run(side, func(t *testing.T) {
			src := &replica.Local{RootPath: t.TempDir()}
			dst := &replica.Local{RootPath: t.TempDir()}
			for target, data := range map[*replica.Local]string{src: "new content", dst: "old content"} {
				if err := os.WriteFile(target.Abs("f"), []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := unix.Setxattr(target.Abs("f"), "user.keep", []byte("old attribute"), 0); err != nil {
					t.Fatal(err)
				}
			}
			attrs, err := xattr.Compile(xattr.Specs{Enabled: true})
			if err != nil {
				t.Fatal(err)
			}
			opt := &scan.Options{Xattrs: attrs}
			source, err := scan.StatFor(src.Abs("f"), opt)
			if err != nil {
				t.Fatal(err)
			}
			source.Fp, err = src.Fingerprint(src.Abs("f"))
			if err != nil {
				t.Fatal(err)
			}
			previous, err := scan.StatFor(dst.Abs("f"), opt)
			if err != nil {
				t.Fatal(err)
			}
			previous.Fp, err = dst.Fingerprint(dst.Abs("f"))
			if err != nil {
				t.Fatal(err)
			}
			changing := &attrChangingSource{Local: src, change: func() {
				target := src
				if side == "destination" {
					target = dst
				}
				if err := unix.Setxattr(target.Abs("f"), "user.keep", []byte("concurrent"), 0); err != nil {
					t.Fatal(err)
				}
			}}
			_, err = CopyFile(changing, dst, src.Abs("f"), dst.Abs("f"), source, &Options{PS: core.PropsSync{Xattrs: true}, Scan: opt, CopyThreshold: -1}, previous)
			if err == nil {
				t.Fatal("overwrote concurrent attribute change")
			}
			data, err := os.ReadFile(dst.Abs("f"))
			if err != nil || string(data) != "old content" {
				t.Fatalf("destination replaced: %q %v", data, err)
			}
		})
	}
}
