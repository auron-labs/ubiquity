package session

import (
	"context"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/prefs"
)

func TestInvalidRootPreferencesFailBeforeSynchronization(t *testing.T) {
	a, b, st := setup(t)
	for _, pref := range []string{"force", "prefer", "forcepartial", "preferpartial", "nodeletion", "noupdate", "nocreation", "nodeletionpartial", "noupdatepartial", "nocreationpartial"} {
		for _, value := range []string{"typo", "ambiguous"} {
			t.Run(pref+"/"+value, func(t *testing.T) {
				spec := value
				if value == "ambiguous" {
					spec = "/"
				}
				if len(pref) >= 7 && pref[len(pref)-7:] == "partial" {
					spec = "Name f -> " + spec
				}
				if _, err := Load(context.Background(), st, []string{a, b}, prefs.CliOverrides{pref: {spec}}); err == nil {
					t.Fatalf("accepted invalid %s=%q", pref, spec)
				}
			})
		}
	}
	for _, pref := range []string{"force", "prefer", "forcepartial", "preferpartial"} {
		t.Run(pref+"/valid", func(t *testing.T) {
			value := a
			if len(pref) >= 7 && pref[len(pref)-7:] == "partial" {
				value = "Name f -> " + a
			}
			if _, err := Load(context.Background(), st, []string{a, b}, prefs.CliOverrides{pref: {value}}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
