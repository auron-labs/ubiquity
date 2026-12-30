package session

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/trace"
)

func TestRetryBoundAndCancellation(t *testing.T) {
	for _, count := range []int{0, 2, -1} {
		t.Run(strconv.Itoa(count), func(t *testing.T) {
			a, b, dir := setup(t)
			writeFile(t, filepath.Join(a, "file"), "preserve source")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			output := &cancelAfterRetryRun{}
			if count < 0 {
				output.cancel = cancel
			}
			logger := trace.New(dir, output)
			defer logger.Close()
			ctx = trace.WithLogger(ctx, logger)
			s, err := Load(ctx, dir, []string{a, b}, prefs.CliOverrides{"batch": {"true"}, "log": {"false"}, "rsync": {"true"}, "retry": {strconv.Itoa(count)}}, prefs.LoadOptions{IgnoreProfile: true})
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", t.TempDir()) // rsync cannot start
			code := Run(ctx, s, output, output)
			wantCode, wantAttempts := 2, count+1
			if count < 0 {
				wantCode, wantAttempts = 3, 1
			}
			if code != wantCode || strings.Count(output.String(), "Failed: file:") != wantAttempts {
				t.Fatalf("retry result %d want %d, attempts want %d:\n%s", code, wantCode, wantAttempts, output.String())
			}
			if readFile(t, filepath.Join(a, "file")) != "preserve source" {
				t.Fatal("failed retries changed source")
			}
			if _, err := os.Stat(filepath.Join(b, "file")); !os.IsNotExist(err) {
				t.Fatalf("failed retries replaced destination: %v", err)
			}
		})
	}
}

type cancelAfterRetryRun struct {
	bytes.Buffer
	cancel context.CancelFunc
}

func (w *cancelAfterRetryRun) Write(data []byte) (int, error) {
	n, err := w.Buffer.Write(data)
	if w.cancel != nil && bytes.Contains(data, []byte("Synchronization incomplete")) {
		w.cancel()
	}
	return n, err
}

// The action log writes with WriteString, which would bypass Write.
func (w *cancelAfterRetryRun) WriteString(s string) (int, error) { return w.Write([]byte(s)) }
