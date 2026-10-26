package session

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

func TestCanceledProfileFallbackDoesNotStartSynchronization(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out bytes.Buffer
	settings, err := LoadInteractive(ctx, t.TempDir(), nil, &out)
	if settings != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("settings=%v error=%v", settings, err)
	}
}
