package prefs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestConvertPRFRoundTrip(t *testing.T) {
	requirePkl(t)
	ctx := context.Background()
	dir := t.TempDir()
	label := "hash # = \"quote\" \\(literal) \t café"
	source := filepath.Join(dir, "source.prf")
	output := filepath.Join(dir, "native.pkl")
	data := "root = one\ninclude shared\nlabel = " + label + "\nmaxthreads = 0xA\n" +
		"fastcheck = auto\nbatch = true\nfat = true\nignore = Name second\n" +
		"moves-experimental = true\nmirror = Name backup\nxattrignore = Name user.test\n"
	if err := os.WriteFile(source, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "shared.prf"), []byte("root = two\nlabel = previous\nignore = Name first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ConvertPRF(ctx, source, output); err != nil {
		t.Fatal(err)
	}
	for _, override := range []CliOverrides{nil, {"fat": {"false"}, "batch": {"false"}, "ignore": {"Name cli"}}} {
		legacy, err := LoadProfile(ctx, dir, "source", override)
		if err != nil {
			t.Fatal(err)
		}
		native, err := LoadProfile(ctx, dir, "native", override)
		if err != nil {
			t.Fatal(err)
		}
		// Pkl decodes empty listings to non-nil slices.
		for _, profile := range []*Profile{legacy, native} {
			fields := reflect.ValueOf(profile).Elem()
			for i := range fields.NumField() {
				field := fields.Field(i)
				if field.Kind() == reflect.Slice && field.Len() == 0 {
					field.SetZero()
				}
			}
		}
		if !reflect.DeepEqual(legacy, native) {
			t.Fatalf("PRF and its conversion differ\nPRF: %+v\nPkl: %+v", legacy, native)
		}
		if native.Label != label || native.Maxthreads != 10 || !native.MovesExperimental ||
			!reflect.DeepEqual(native.Roots, []string{"one", "two"}) || native.Ignore[0] != "Name first" {
			t.Fatalf("converted values lost: %+v", native)
		}
	}
	before, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if err := ConvertPRF(ctx, source, output); !errors.Is(err, os.ErrExist) {
		t.Fatalf("second conversion should reject existing destination, got %v", err)
	}
	after, err := os.ReadFile(output)
	if err != nil || string(after) != string(before) {
		t.Fatalf("existing destination changed: %v", err)
	}
}

func TestAddIgnoreToPRF(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	input := filepath.Join(dir, "default.prf")
	if err := os.WriteFile(input, []byte("# preserved\nignore = Name first"), 0o600); err != nil {
		t.Fatal(err)
	}
	target, err := AddIgnore(ctx, dir, "default", "", "Name next")
	if err != nil || target != input {
		t.Fatalf("ignore saved to %q: %v", target, err)
	}
	profile, err := LoadProfile(ctx, dir, "default", nil)
	if err != nil || !reflect.DeepEqual(profile.Ignore, []string{"Name first", "Name next"}) {
		t.Fatalf("saved ignore was not reloaded: %+v, %v", profile, err)
	}
	target, err = AddIgnore(ctx, dir, "default", "other", "Name other")
	if err != nil || target != filepath.Join(dir, "other.prf") {
		t.Fatalf("ignore saved to %q: %v", target, err)
	}
}
