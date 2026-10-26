package cli

import "testing"

// Uarg.Bool accepts only OCaml's lowercase boolean literals. A malformed
// argument must fail during parsing, before opening replicas or archives.
func TestBooleanLiterals(t *testing.T) {
	for _, name := range []string{"dumbtty", "batch", "confirmbigdeletes", "fastcheck", "color"} {
		for _, value := range []string{"true", "false", "default", "TRUE", "yes", "no", "1", "auto", ""} {
			t.Run(name+"="+value, func(t *testing.T) {
				_, err := Parse([]string{"/a", "/b", "-" + name + "=" + value})
				wantOK := value == "true" || value == "false" || value == "default" && (name == "fastcheck" || name == "color")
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
