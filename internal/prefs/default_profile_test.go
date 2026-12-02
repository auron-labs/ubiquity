package prefs

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// zeroEmptySlices makes profiles comparable: Pkl decodes empty listings to
// non-nil slices.
func zeroEmptySlices(profile *Profile) *Profile {
	for _, field := range reflect.ValueOf(profile).Elem().Fields() {
		if field.Kind() == reflect.Slice && field.Len() == 0 {
			field.SetZero()
		}
	}
	return profile
}

// DefaultProfile and applyFATDefaults replace schema evaluation for .prf
// profiles and -selftest, so they must agree with pkl/Unison.pkl.
func TestBuiltinDefaultsMatchSchema(t *testing.T) {
	requirePkl(t)
	ctx := context.Background()
	dir := t.TempDir()
	for _, overrides := range []CliOverrides{nil, {"fat": {"true"}}} {
		evaluated, err := LoadProfile(ctx, dir, "default", overrides)
		if err != nil {
			t.Fatal(err)
		}
		builtin, err := LoadProfile(ctx, dir, "default", overrides, LoadOptions{IgnoreProfile: true})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(zeroEmptySlices(evaluated), zeroEmptySlices(builtin)) {
			t.Errorf("overrides %v: built-in defaults differ from the schema\nPkl: %+v\nGo:  %+v", overrides, evaluated, builtin)
		}
	}
}

func TestDefaultProfilePersistsWithoutCLIOverrides(t *testing.T) {
	requirePkl(t)
	dir := filepath.Join(t.TempDir(), "state")
	ctx := context.Background()
	profile, err := LoadProfile(ctx, dir, "default", CliOverrides{"label": {"temporary"}, "fat": {"true"}})
	if err != nil {
		t.Fatal(err)
	}
	if profile.Label != "temporary" || profile.Perms != 0 {
		t.Fatalf("initial overrides lost: %+v", profile)
	}
	path := filepath.Join(dir, "default.pkl")
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("default profile permissions: %v %v", info, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.HasPrefix(string(data), "amends ") || strings.Contains(string(data), "temporary") {
		t.Fatalf("invalid persisted defaults: %q %v", data, err)
	}
	profile, err = LoadProfile(ctx, dir, "default", nil)
	if err != nil {
		t.Fatal(err)
	}
	if profile.Label != "" || profile.Perms != DefaultProfile().Perms {
		t.Fatal("CLI values leaked into the persisted profile")
	}
	if err := os.WriteFile(path, append(data, []byte("label = \"saved\"\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	profile, err = LoadProfile(ctx, dir, "default", nil)
	if err != nil || profile.Label != "saved" {
		t.Fatalf("existing profile replaced or ignored: %+v %v", profile, err)
	}
}

func TestDefaultProfileCreationFailure(t *testing.T) {
	dir := t.TempDir()
	blocked := filepath.Join(dir, "file")
	if err := os.WriteFile(blocked, []byte("retain"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadProfile(context.Background(), filepath.Join(blocked, "state"), "default", nil); err == nil {
		t.Fatal("profile creation failure silently used defaults")
	}
	data, err := os.ReadFile(blocked)
	if err != nil || string(data) != "retain" {
		t.Fatal("failed profile creation changed the existing file")
	}
}
