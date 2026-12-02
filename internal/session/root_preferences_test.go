package session

import (
	"context"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/prefs"
)

func TestRootPreferenceValidation(t *testing.T) {
	a, b, st := setup(t)
	load := func(pref, value string) error {
		if strings.HasSuffix(pref, "partial") {
			value = "Name f -> " + value
		}
		_, err := Load(context.Background(), st, []string{a, b}, prefs.CliOverrides{pref: {value}})
		return err
	}
	for _, pref := range []string{"force", "prefer", "forcepartial", "preferpartial", "nodeletion", "noupdate", "nocreation", "nodeletionpartial", "noupdatepartial", "nocreationpartial"} {
		for _, value := range []string{"typo", "/", "true"} {
			err := load(pref, value)
			if want := `preference "` + pref + `": "` + value + `" does not uniquely identify a root`; err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s=%s: error %v, want %q", pref, value, err, want)
			}
		}
	}
	for _, pref := range []string{"force", "prefer", "forcepartial", "preferpartial"} {
		for _, value := range []string{a, "newer"} {
			if err := load(pref, value); err != nil {
				t.Errorf("%s=%s: %v", pref, value, err)
			}
		}
		err := load(pref, "older")
		if want := "'" + pref + "=older' preference can only be used with 'times=true'"; err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s=older: error %v, want %q", pref, err, want)
		}
	}
}
