package prefs

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
