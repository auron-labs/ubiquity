package prop

import (
	"os"
	"testing"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
)

// Time.diff (props.ml:526): a synchronized time within the one-second
// tolerance of the destination's is left alone; a larger difference is applied.
func TestSetPropsAppliesOnlyDissimilarTimes(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  time.Time
		want time.Time
	}{
		{"within tolerance", time.Unix(1700000000, 900_000_000), time.Unix(1700000000, 100_000_000)},
		{"outside tolerance", time.Unix(1700000500, 0), time.Unix(1700000500, 0)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dst := &replica.Local{RootPath: t.TempDir()}
			path := dst.Abs("f")
			if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(path, time.Unix(1700000000, 100_000_000), time.Unix(1700000000, 100_000_000)); err != nil {
				t.Fatal(err)
			}
			opt := &scan.Options{PS: core.PropsSync{Times: true}}
			current, err := scan.StatFor(path, opt)
			if err != nil {
				t.Fatal(err)
			}
			if current.Fp, err = dst.Fingerprint(path); err != nil {
				t.Fatal(err)
			}
			src := current.Desc
			src.Mtime = tc.src.UnixNano()
			o := &Options{PS: core.PropsSync{Times: true}}
			if _, err := SetProps(dst, path, "f", src, o, current); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if !info.ModTime().Equal(tc.want) {
				t.Fatalf("mtime %v, want %v", info.ModTime(), tc.want)
			}
		})
	}
}
