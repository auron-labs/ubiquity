package session

import (
	"context"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/prefs"
)

func TestFATDefaultsRespectExplicitCLIValues(t *testing.T) {
	a, b, st := setup(t)
	for _, override := range []bool{false, true} {
		options := prefs.CliOverrides{"fat": {"true"}}
		if override {
			options["perms"], options["dontchmod"], options["links"] = []string{"511"}, []string{"false"}, []string{"true"}
			options["ignorecase"], options["ignoreinodenumbers"] = []string{"false"}, []string{"false"}
		}
		s, err := Load(context.Background(), st, []string{a, b}, options)
		if err != nil {
			t.Fatal(err)
		}
		if override {
			if s.PS.PermMask != 511 || s.Prop.DontChmod || s.LinksOff || s.Case != core.CaseSensitive || s.Prof.Ignoreinodenumbers {
				t.Fatalf("FAT replaced explicit CLI values: %+v", s)
			}
		} else if s.PS.PermMask != 0 || !s.Prop.DontChmod || !s.LinksOff || s.Case == core.CaseSensitive || !s.Prof.Ignoreinodenumbers {
			t.Fatalf("FAT defaults not applied: %+v", s)
		}
	}
}

func TestTimeDirectionValidationMatchesReference(t *testing.T) {
	a, b, st := setup(t)
	for _, pref := range []string{"force", "prefer", "forcepartial", "preferpartial"} {
		for _, value := range []string{"older", "newer"} {
			spec := value
			if pref == "forcepartial" || pref == "preferpartial" {
				spec = "Name f -> " + value
			}
			_, err := Load(context.Background(), st, []string{a, b}, prefs.CliOverrides{pref: {spec}})
			if value == "newer" && err != nil {
				t.Errorf("%s=newer requires no times: %v", pref, err)
			}
			if value == "older" {
				if err == nil {
					t.Errorf("%s=older must require times", pref)
				}
			}
		}
	}
	for _, pref := range []string{"nodeletion", "noupdate", "nocreation", "nodeletionpartial", "noupdatepartial", "nocreationpartial"} {
		value := "true"
		if len(pref) > 7 && pref[len(pref)-7:] == "partial" {
			value = "Name f -> true"
		}
		if _, err := Load(context.Background(), st, []string{a, b}, prefs.CliOverrides{pref: {value}}); err == nil {
			t.Errorf("%s incorrectly accepted true as a boolean", pref)
		}
	}
}

func TestMalformedPatternPreferencesFailLoad(t *testing.T) {
	a, b, st := setup(t)
	for _, pref := range []string{
		"ignore", "ignorenot", "follow", "atomic", "merge", "immutable", "immutablenot",
		"backup", "backupnot", "backupcurr", "backupcurrnot", "sortfirst", "sortlast",
		"forcepartial", "preferpartial", "nodeletionpartial", "noupdatepartial", "nocreationpartial",
	} {
		t.Run(pref, func(t *testing.T) {
			_, err := Load(context.Background(), st, []string{a, b}, prefs.CliOverrides{pref: {"Regex [ -> x"}})
			if err == nil || !strings.Contains(err.Error(), "malformed regular expression") {
				t.Fatalf("%s: error %v", pref, err)
			}
		})
	}
}
