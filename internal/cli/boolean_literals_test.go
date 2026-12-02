package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/prefs/tristate"
)

func profileFor(t *testing.T, overrides prefs.CliOverrides) prefs.Profile {
	t.Helper()
	profile := prefs.DefaultProfile()
	if err := prefs.ApplyCLI(&profile, overrides); err != nil {
		t.Fatal(err)
	}
	return profile
}

// Uarg.Bool accepts only OCaml's lowercase boolean literals. A malformed
// argument must fail during parsing, before opening replicas or archives.
func TestBooleanLiterals(t *testing.T) {
	for _, name := range []string{"dumbtty", "batch", "confirmbigdeletes"} {
		for _, value := range []string{"default", "TRUE", "yes", "1", ""} {
			if _, err := Parse([]string{"/a", "/b", "-" + name + "=" + value}); err == nil {
				t.Errorf("-%s=%s accepted", name, value)
			}
		}
	}
	parsed, err := Parse([]string{"/a", "/b", "-batch", "-confirmbigdeletes=false", "-dumbtty=true"})
	if err != nil {
		t.Fatal(err)
	}
	profile := profileFor(t, parsed.Overrides)
	if !profile.Batch || profile.Confirmbigdel || profile.Dumbtty != tristate.True || len(parsed.Positionals) != 2 {
		t.Fatalf("booleans resolved to batch=%v confirmbigdel=%v dumbtty=%q, positionals %q", profile.Batch, profile.Confirmbigdel, profile.Dumbtty, parsed.Positionals)
	}
}

// Tri-state preferences take any value, mapped like Prefs.createBoolWithDefault:
// yes/true, default/auto, anything else false, from the command line and from
// preference files alike.
func TestTriStateValuesResolveLikeSource(t *testing.T) {
	for value, want := range map[string]tristate.TriState{
		"true": tristate.True, "yes": tristate.True, "default": tristate.Default, "auto": tristate.Default,
		"false": tristate.False, "no": tristate.False, "TRUE": tristate.False, "1": tristate.False, "": tristate.False,
	} {
		t.Run(value, func(t *testing.T) {
			parsed, err := Parse([]string{"-ignorecase", value, "-links=" + value})
			if err != nil {
				t.Fatal(err)
			}
			profile := profileFor(t, parsed.Overrides)
			if profile.Ignorecase != want || profile.Links != want {
				t.Fatalf("command line: ignorecase=%q links=%q, want %q", profile.Ignorecase, profile.Links, want)
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "fragment"), []byte("links = "+value+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			parsed, err = Parse([]string{"-source", "fragment"})
			if err != nil {
				t.Fatal(err)
			}
			overrides, err := parsed.ExpandFiles(dir)
			if err != nil {
				t.Fatal(err)
			}
			if got := profileFor(t, overrides).Links; got != want {
				t.Fatalf("preference file: links=%q, want %q", got, want)
			}
		})
	}
}

// Tri-state prefs are non-bool options in Source: they require an argument
// in either the `-name v` or `-name=v` form, and a bare `-name` is a usage
// error (uarg.ml; C-CLI-2, C-CLI-3).
func TestTriStateFlagsRequireValue(t *testing.T) {
	for _, name := range []string{"fastcheck", "ignorecase", "unicode", "links", "rsrc", "color"} {
		if _, err := Parse([]string{"/a", "/b", "-" + name}); err == nil {
			t.Errorf("bare -%s: expected missing-argument error", name)
		}
		p, err := Parse([]string{"/a", "/b", "-" + name, "default"})
		if err != nil {
			t.Fatalf("-%s default: %v", name, err)
		}
		if got := p.Overrides[name]; len(got) != 1 || got[0] != "default" {
			t.Fatalf("-%s default: overrides=%v", name, got)
		}
		if len(p.Positionals) != 2 {
			t.Fatalf("-%s default: positionals=%v", name, p.Positionals)
		}
	}
}
