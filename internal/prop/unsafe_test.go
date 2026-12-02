package prop

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
)

func unsafeTestInfo(t *testing.T, target *replica.Local, pseudo bool) *scan.Info {
	t.Helper()
	info, err := target.Lstat(target.Abs("f"))
	if err != nil {
		t.Fatal(err)
	}
	info.Pseudo = pseudo
	if pseudo {
		info.Fp = core.PseudoFingerprint("f", info.Desc.Size)
	} else {
		info.Fp, err = target.Fingerprint(target.Abs("f"))
		if err != nil {
			t.Fatal(err)
		}
	}
	return info
}

type wrongPseudoReader struct{ *replica.Local }

func (s *wrongPseudoReader) ReadFileAt(string, int64) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("wrong")), nil
}

func TestPseudoCopyStillComparesTransferredBytesWithSource(t *testing.T) {
	src, dst := &replica.Local{RootPath: t.TempDir()}, &replica.Local{RootPath: t.TempDir()}
	for target, data := range map[*replica.Local]string{src: "fresh", dst: "preserve"} {
		if err := os.WriteFile(target.Abs("f"), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	source, previous := unsafeTestInfo(t, src, true), unsafeTestInfo(t, dst, false)
	if _, err := CopyFile(&wrongPseudoReader{src}, dst, src.Abs("f"), dst.Abs("f"), source, &Options{CopyThreshold: -1}, previous); err == nil {
		t.Fatal("accepted bytes that differ from current source")
	}
	data, err := os.ReadFile(dst.Abs("f"))
	if err != nil || string(data) != "preserve" {
		t.Fatalf("destination changed: %q %v", data, err)
	}
}

func TestPseudoDestinationAndRealDestinationRemainDistinct(t *testing.T) {
	for _, pseudo := range []bool{false, true} {
		name := "real"
		if pseudo {
			name = "pseudo"
		}
		t.Run(name, func(t *testing.T) {
			src, dst := &replica.Local{RootPath: t.TempDir()}, &replica.Local{RootPath: t.TempDir()}
			for target, data := range map[*replica.Local]string{src: "copied", dst: "old"} {
				if err := os.WriteFile(target.Abs("f"), []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			source, previous := unsafeTestInfo(t, src, false), unsafeTestInfo(t, dst, pseudo)
			if err := os.WriteFile(dst.Abs("f"), []byte("changed since scan"), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := CopyFile(src, dst, src.Abs("f"), dst.Abs("f"), source, &Options{CopyThreshold: -1}, previous)
			if (err == nil) != pseudo {
				t.Fatalf("pseudo=%v: %v", pseudo, err)
			}
			want := "changed since scan"
			if pseudo {
				want = "copied"
			}
			data, err := os.ReadFile(dst.Abs("f"))
			if err != nil || string(data) != want {
				t.Fatalf("destination %q, want %q (%v)", data, want, err)
			}
		})
	}
}

func TestPseudoVersionStillRejectsTypeChanges(t *testing.T) {
	target := &replica.Local{RootPath: t.TempDir()}
	if err := os.WriteFile(target.Abs("f"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	previous := unsafeTestInfo(t, target, true)
	if err := os.Remove(target.Abs("f")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("other", target.Abs("f")); err != nil {
		t.Fatal(err)
	}
	if err := Verify(target, target.Abs("f"), "f", previous, nil); err == nil {
		t.Fatal("accepted a type change under a pseudo-version")
	}
}

func TestPropertyUpdateRetainsPseudoContentVersion(t *testing.T) {
	target := &replica.Local{RootPath: t.TempDir()}
	if err := os.WriteFile(target.Abs("f"), []byte("unknown contents"), 0o644); err != nil {
		t.Fatal(err)
	}
	previous := unsafeTestInfo(t, target, true)
	wanted := previous.Desc
	wanted.Perm = 0o600
	post, err := SetProps(target, target.Abs("f"), "f", wanted, &Options{PS: core.PropsSync{PermMask: 0o777}}, previous)
	if err != nil {
		t.Fatal(err)
	}
	if !post.Pseudo || post.Fp != previous.Fp || post.Desc.Perm&0o777 != 0o600 {
		t.Fatalf("metadata update relabeled unknown content: %#v", post)
	}
	data, err := os.ReadFile(target.Abs("f"))
	if err != nil || string(data) != "unknown contents" {
		t.Fatalf("contents changed: %q %v", data, err)
	}
}
