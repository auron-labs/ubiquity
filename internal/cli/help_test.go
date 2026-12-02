package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestHelpStopsArgumentParsing(t *testing.T) {
	for _, args := range [][]string{{"-help"}, {"-help=false"}, {"-help=invalid"}, {"-help", "-unknown"}, {"-version", "-help"}, {"-doc", "topics", "-help"}} {
		if _, err := Parse(args); !errors.Is(err, ErrHelpRequested) {
			t.Errorf("Parse(%q) = %v, want help", args, err)
		}
	}
	if _, err := Parse([]string{"-unknown", "-help"}); err == nil || errors.Is(err, ErrHelpRequested) {
		t.Fatalf("earlier argument error lost: %v", err)
	}
	parsed, err := Parse([]string{"-label", "-help", "-version"})
	if err != nil || parsed.Overrides["label"][0] != "-help" {
		t.Fatalf("help consumed as an option value: %v %v", parsed, err)
	}
}

func TestNativeHelpAndManual(t *testing.T) {
	var help bytes.Buffer
	Help(&help)
	for _, text := range []string{"-root", "-times", "-moves-experimental", "-watchBackend", "Map canonical archive root identities", "-sshargs"} {
		if !strings.Contains(help.String(), text) {
			t.Errorf("help missing %q", text)
		}
	}
	var manual bytes.Buffer
	documentation(&manual, "all")
	for _, text := range []string{"Pkl", "SQLite", "SHA-256", "roots: Listing", "ignore: Listing", "UNISONBACKUPDIR", "ssh://user@host//absolute/path"} {
		if !strings.Contains(manual.String(), text) {
			t.Errorf("manual missing %q", text)
		}
	}
	if strings.Contains(manual.String(), "not recognized") || strings.Contains(manual.String(), "port in progress") {
		t.Fatal("manual still contains a placeholder")
	}
}

func TestSourceOptionPrefixes(t *testing.T) {
	for _, arg := range []string{"--version", "--help", "--batch", "--", "-"} {
		_, err := Parse([]string{arg})
		var argument *ArgError
		if !errors.As(err, &argument) || !strings.Contains(argument.Msg, "`"+arg+"'") {
			t.Errorf("Parse(%q) = %v, want unknown option with original spelling", arg, err)
		}
		parsed, err := Parse([]string{"-label", arg, "-version"})
		if err != nil || parsed.Overrides["label"][0] != arg {
			t.Errorf("literal option value %q lost: %v %v", arg, parsed, err)
		}
	}
	if _, err := Parse([]string{"-help", "--"}); !errors.Is(err, ErrHelpRequested) {
		t.Fatalf("help failed to stop before rejected dash: %v", err)
	}
	for _, args := range [][]string{{"-", "--"}, {"--", "-"}} {
		_, err := Parse(args)
		if err == nil || !strings.Contains(err.Error(), "`"+args[0]+"'") {
			t.Errorf("first rejected dash lost: %q %v", args, err)
		}
	}
}
