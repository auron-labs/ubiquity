package prefs

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestIgnoreProfileSkipsFilesAndEvaluator(t *testing.T) {
	t.Setenv("PKL_EXEC", filepath.Join(t.TempDir(), "no-evaluator"))
	for _, existing := range []bool{false, true} {
		dir := t.TempDir()
		path := filepath.Join(dir, "default.pkl")
		if existing {
			if err := os.WriteFile(path, []byte("invalid Pkl: do not evaluate"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		overrides := CliOverrides{"perms": {"0o700"}, "links": {"true"}}
		prepared := false
		profile, err := LoadProfile(context.Background(), dir, "default", overrides, LoadOptions{
			IgnoreProfile: true,
			PrepareOverrides: func() (CliOverrides, error) {
				prepared = true
				return CliOverrides{"perms": {"0o700"}, "links": {"true"}, "fat": {"true"}}, nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if !prepared || !profile.Fat || !profile.Dontchmod || !profile.Ignoreinodenumbers || profile.Ignorecase != "true" || profile.Perms != 0o700 || profile.Links != "true" {
			t.Fatalf("defaults/explicit overrides lost: %+v", profile)
		}
		files, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		want := 0
		if existing {
			want = 1
		}
		if len(files) != want {
			t.Fatalf("ignored profile created files: %v", files)
		}
	}
}
