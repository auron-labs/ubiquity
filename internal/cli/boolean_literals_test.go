package cli

import "testing"

// Uarg.Bool accepts only OCaml's lowercase boolean literals. A malformed
// argument must fail during parsing, before opening replicas or archives.
func TestBooleanLiterals(t *testing.T) {
	for _, name := range []string{"dumbtty", "batch", "confirmbigdeletes", "fastcheck", "color"} {
		for _, value := range []string{"true", "false", "default", "TRUE", "yes", "no", "1", "auto", ""} {
			t.Run(name+"="+value, func(t *testing.T) {
				_, err := Parse([]string{"/a", "/b", "-" + name + "=" + value})
				wantOK := value == "true" || value == "false"
				if name == "fastcheck" || name == "color" {
					wantOK = value == "true" || value == "false" || value == "default" ||
						value == "yes" || value == "no" || value == "auto" || value == "TRUE"
				}
				if (err == nil) != wantOK {
					t.Fatalf("parse error=%v; want accepted=%v", err, wantOK)
				}
			})
		}
		if name != "fastcheck" && name != "color" {
			if _, err := Parse([]string{"/a", "/b", "-" + name}); err != nil {
				t.Errorf("bare -%s: %v", name, err)
			}
		}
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
