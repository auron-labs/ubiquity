package replica

import (
	"strings"
	"testing"
)

func TestConcurrentSSHStderrDiagnostics(t *testing.T) {
	buffer := &capBuf{max: 64}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 2000; i++ {
			buffer.Write([]byte("stderr diagnostic\n"))
		}
	}()
	for i := 0; i < 2000; i++ {
		if got := buffer.String(); len(got) > 64 {
			t.Errorf("diagnostic buffer exceeded its cap: %d", len(got))
			break
		}
	}
	<-done
	payload := strings.Repeat("x", 100) + "tail"
	buffer.Write([]byte(payload))
	if got, want := buffer.String(), payload[len(payload)-64:]; got != want {
		t.Fatalf("last diagnostic bytes %q, want %q", got, want)
	}
}
