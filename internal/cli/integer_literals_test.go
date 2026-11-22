package cli

import (
	"testing"

	"github.com/aaronflorey/unison-rs/internal/prefs"
)

func TestIntegerLiteralsReachProfileUnchanged(t *testing.T) {
	for literal, want := range map[string]int{"0o644": 0o644, "0x1a4": 0o644, "0b110100100": 0o644, "0644": 644, "-1": -1, "420": 420, "1_000": 1000, "644_": 644, "6__44": 644, "-0o644": -0o644} {
		t.Run(literal, func(t *testing.T) {
			parsed, err := Parse([]string{"/a", "/b", "-perms", literal})
			if err != nil {
				t.Fatal(err)
			}
			profile := prefs.DefaultProfile()
			if err := prefs.ApplyCLI(&profile, parsed.Overrides); err != nil {
				t.Fatal(err)
			}
			if profile.Perms != want {
				t.Fatalf("perms=%d, want %d", profile.Perms, want)
			}
		})
	}
	for _, bad := range []string{"0o888", "12junk", "0x", "", "_644", "0x_1a4", "0_o644"} {
		if _, err := Parse([]string{"/a", "/b", "-perms", bad}); err == nil {
			t.Errorf("accepted invalid integer %q", bad)
		}
	}
}
