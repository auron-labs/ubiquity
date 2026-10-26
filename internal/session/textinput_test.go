package session

import (
	"bufio"
	"bytes"
	"strings"
	"testing"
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

func TestPromptInputRetriesInvalidCommands(t *testing.T) {
	var out bytes.Buffer
	in := &textInput{reader: bufio.NewReader(strings.NewReader("?z\ny\n")), out: &out}
	if !in.ask("continue", "y", "n", "") || in.err != nil {
		t.Fatalf("%s; error %v", out.String(), in.err)
	}
}
