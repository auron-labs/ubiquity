package session

import (
	"context"
	"io"

	"github.com/aaronflorey/unison-rs/internal/core"
)

// Run retries transport failures, rescanning the configured paths each time.
func Run(ctx context.Context, s *Settings, out, errw io.Writer) int {
	tries := s.Prof.Retry
	if tries == 0 {
		return runOnce(ctx, s, out, errw, nil)
	}
	settings := *s
	if !settings.Batch && settings.input == nil {
		settings.input = &textInput{}
	}
	for {
		if ctx.Err() != nil {
			return core.ExitFatal
		}
		failed := false
		code := runOnce(ctx, &settings, out, errw, &failed)
		if code != core.ExitFailed || !failed || tries == 0 {
			return code
		}
		tries--
	}
}
