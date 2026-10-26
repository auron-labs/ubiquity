package session

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPromptInputPreservesBufferedResponses(t *testing.T) {
	for _, answers := range []string{"y\nn\n", "yn\n", "yn"} {
		var out bytes.Buffer
		in := &textInput{reader: bufio.NewReader(strings.NewReader(answers)), out: &out}
		if !in.ask("first", "y", "n", "") || in.ask("second", "y", "n", "") || in.err != nil {
			t.Fatalf("answers %q: %s; error %v", answers, out.String(), in.err)
		}
		if in.ask("third", "y", "n", "") || in.err == nil {
			t.Fatalf("answers %q: EOF was not recorded", answers)
		}
	}
}

func TestRawInputReadsKeysWithoutNewline(t *testing.T) {
	for _, input := range []string{"d", "\x1b[C"} {
		in := &textInput{reader: bufio.NewReader(strings.NewReader(input)), raw: true}
		key, err := in.key()
		if key != input || err != nil {
			t.Fatalf("key=%q error=%v", key, err)
		}
	}
}

func TestTerminalInputCancellation(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { var b [1]byte; _, err := (terminalInput{ctx, r}).Read(b[:]); done <- err }()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error=%v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("blocked input ignored cancellation")
	}
}

func TestPromptInputRetriesInvalidCommands(t *testing.T) {
	var out bytes.Buffer
	in := &textInput{reader: bufio.NewReader(strings.NewReader("?z\ny\n")), out: &out}
	if !in.ask("continue", "y", "n", "") || in.err != nil {
		t.Fatalf("%s; error %v", out.String(), in.err)
	}
}
