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

// Help lists schema preferences under their command-line names, CLI-only
// options with descriptions, and aliases; undocumented options stay hidden.
func TestHelpListsPublicOptions(t *testing.T) {
	var help bytes.Buffer
	Help(&help)
	for _, text := range []string{"\n  -root ", "\n  -sshargs ", "\n  -nocreationpartial ", "\n  -version ", "\n  -moves-experimental -> -movesexperimental\n", "Map canonical archive root identities"} {
		if !strings.Contains(help.String(), text) {
			t.Errorf("help missing %q", text)
		}
	}
	for _, text := range []string{"\n  -roots ", "\n  -interactiveignore ", "\n  -expert ", "\n  -showprev "} {
		if strings.Contains(help.String(), text) {
			t.Errorf("help lists %q", text)
		}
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
