package cli

import (
	"errors"
	"testing"
)

// Values that look like options are consumed verbatim:
// "-sshargs -C", "-sshargs -o BatchMode=yes", negative numbers, and
// "spec -> value" list entries all keep their bytes (C-CLI-2: non-bool
// prefs take `-name v`).
func TestFlagValuesWithDashes(t *testing.T) {
	p, err := Parse([]string{"/a", "/b", "-sshargs", "-o BatchMode=yes -o ConnectTimeout=5"})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Overrides["sshargs"]; len(got) != 1 || got[0] != "-o BatchMode=yes -o ConnectTimeout=5" {
		t.Fatalf("sshargs=%v", got)
	}
	p, err = Parse([]string{"/a", "/b", "-sshargs=-C"})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Overrides["sshargs"]; len(got) != 1 || got[0] != "-C" {
		t.Fatalf("sshargs=%v", got)
	}
	// int pref with a negative value
	p, err = Parse([]string{"/a", "/b", "-maxsizethreshold", "-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Overrides["maxsizethreshold"]; len(got) != 1 || got[0] != "-1" {
		t.Fatalf("maxsizethreshold=%v", got)
	}
	// a bool flag does NOT consume the next arg even if it looks like a flag
	p, err = Parse([]string{"/a", "/b", "-batch", "-times"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Overrides["batch"]) != 1 || len(p.Overrides["times"]) != 1 {
		t.Fatalf("overrides=%v", p.Overrides)
	}
}

// Diagnostics use uarg.ml's wording with the option as spelled.
func TestArgumentErrorText(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-batch=yes"}, "wrong argument `yes'; option `-batch' expects a boolean"},
		{[]string{"-confirmbigdeletes=no"}, "wrong argument `no'; option `-confirmbigdeletes' expects a boolean"},
		{[]string{"-perms", "x"}, "wrong argument `x'; option `-perms' expects an integer"},
		{[]string{"-label"}, "option `-label' needs an argument"},
		{[]string{"-nosuch=1"}, "unknown option `-nosuch'"},
		{[]string{"-clienthostname", "x"}, "unknown option `-clienthostname'"},
		{[]string{"-movesexperimental"}, "unknown option `-movesexperimental'"},
		{[]string{"-movesExperimental"}, "unknown option `-movesExperimental'"},
		{[]string{"-rshcmd", "rsh"}, "the rshcmd preference is no longer supported (use sshcmd)"},
	} {
		_, err := Parse(tc.args)
		var argument *ArgError
		if !errors.As(err, &argument) || argument.Msg != tc.want {
			t.Errorf("Parse(%q) = %v, want %q", tc.args, err, tc.want)
		}
	}
}

func TestUpstreamSpellingsAccepted(t *testing.T) {
	p, err := Parse([]string{"-clientHostName", "x", "-moves-experimental"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Overrides["clienthostname"]) != 1 || len(p.Overrides["movesexperimental"]) != 1 {
		t.Fatalf("overrides=%v", p.Overrides)
	}
}
