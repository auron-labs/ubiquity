package terminal

import (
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
		in := NewInput(strings.NewReader(answers))
		in.Open(context.Background(), &out, false)
		if !in.Ask("first", "y", "n", "") || in.Ask("second", "y", "n", "") || in.Err() != nil {
			t.Fatalf("answers %q: %s; error %v", answers, out.String(), in.Err())
		}
		if in.Ask("third", "y", "n", "") || in.Err() == nil {
			t.Fatalf("answers %q: EOF was not recorded", answers)
		}
	}
}

func TestRawInputReadsKeysWithoutNewline(t *testing.T) {
	for _, input := range []string{"d", "\x1b[C"} {
		in := NewInput(strings.NewReader(input))
		in.raw = true
		key, err := in.Key()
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
	in := NewInput(r)
	in.Open(ctx, nil, false)
	done := make(chan error, 1)
	go func() { var b [1]byte; _, err := (pollReader{in}).Read(b[:]); done <- err }()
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
	in := NewInput(strings.NewReader("?z\ny\n"))
	in.Open(context.Background(), &out, false)
	if !in.Ask("continue", "y", "n", "") || in.Err() != nil {
		t.Fatalf("%s; error %v", out.String(), in.Err())
	}
}

func TestAskWithHelpListsCommandsAndRejectsUnknownKeys(t *testing.T) {
	var out bytes.Buffer
	in := NewInput(strings.NewReader("?\nz\ny\n"))
	in.Open(context.Background(), &out, false)
	if !in.AskWithHelp("Go? ", "y", "n", "", []HelpRow{{Keys: "y", Doc: "Yes"}}) {
		t.Fatalf("answer not accepted: %q", out.String())
	}
	want := "Go? ?Commands:\n  y                     Yes\n" +
		"Go? zUnrecognized command 'z': try again  [type '?' or F1 for help]\n" +
		"Go? y"
	if out.String() != want {
		t.Fatalf("output %q, want %q", out.String(), want)
	}
}
