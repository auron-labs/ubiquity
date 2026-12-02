package session

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/terminal"
)

func TestInteractiveIgnoreSurvivesReusedSettings(t *testing.T) {
	if os.Getenv("PKL_EXEC") == "" {
		if _, err := exec.LookPath("pkl"); err != nil {
			t.Skip("Pkl executable required for native profile persistence")
		}
	}
	a, b, state := setup(t)
	writeFile(t, filepath.Join(a, "f"), "original")
	writeFile(t, filepath.Join(b, "f"), "original")
	if code, out := runSync(t, a, b, state, nil); code != 0 {
		t.Fatal(code, out)
	}
	writeFile(t, filepath.Join(a, "f"), "left change")
	writeFile(t, filepath.Join(b, "f"), "right change")
	s, err := Load(context.Background(), state, []string{a, b}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func(stdin *terminal.Input) { terminal.Stdin = stdin }(terminal.Stdin)
	terminal.Stdin = terminal.NewInput(strings.NewReader("I\n"))
	before := append([]string(nil), s.Prof.Ignore...)
	var out bytes.Buffer
	if code := Run(context.Background(), s, &out, &out); code != 0 {
		t.Fatal(code, out.String())
	}
	if !slices.Equal(s.Prof.Ignore, before) || s.Matcher.Test("f") {
		t.Fatalf("interactive action mutated configuration: ignores=%q matcher=%v", s.Prof.Ignore, s.Matcher.Test("f"))
	}
	if err := os.Remove(prefs.ProfilePath(state, "default")); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := Run(context.Background(), s, &out, &out); code != 0 {
		t.Fatal(code, out.String())
	}
	if readFile(t, filepath.Join(a, "f")) != "left change" || readFile(t, filepath.Join(b, "f")) != "right change" {
		t.Fatal("ignored files changed on the next run")
	}
}
