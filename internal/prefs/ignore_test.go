package prefs

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

func requirePkl(t *testing.T) {
	t.Helper()
	if os.Getenv("PKL_EXEC") != "" {
		return
	}
	if _, err := exec.LookPath("pkl"); err != nil {
		t.Skip("Pkl executable required for native profile persistence")
	}
}

func TestInteractiveIgnorePreservesProfileSourceAndLinks(t *testing.T) {
	requirePkl(t)
	for _, link := range []string{"plain", "symlink", "hardlink"} {
		t.Run(link, func(t *testing.T) {
			dir := t.TempDir()
			schema, err := profileSchema(dir)
			if err != nil {
				t.Fatal(err)
			}
			example := "local example = \"\"\"\n" + ignoreBegin + ignoreEnd + "\"\"\"\n"
			original := "amends \"" + schema + "\"\n" + example + "local interpolation = \"example: \\(#\"literal }\"#)\"\nlocal initial = \"Path keep\"\nignore = new Listing { initial }\n"
			profile := filepath.Join(dir, "original.pkl")
			if err := os.WriteFile(profile, []byte(original), 0o640); err != nil {
				t.Fatal(err)
			}
			name := "original"
			if link != "plain" {
				name = "linked"
				create := os.Link
				if link == "symlink" {
					create = os.Symlink
				}
				if err := create(profile, filepath.Join(dir, name+".pkl")); err != nil {
					t.Fatal(err)
				}
			}
			before, err := os.Stat(profile)
			if err != nil {
				t.Fatal(err)
			}
			patterns := []string{"Path {first}", `Name {a\,b}`, "Path {invalid-\xff}", "Path {line\nbreak}"}
			for i, rule := range patterns {
				if _, err := AddIgnore(context.Background(), dir, name, "", rule); err != nil {
					t.Fatal(err)
				}
				if i == 0 {
					f, err := os.OpenFile(profile, os.O_WRONLY|os.O_APPEND, 0)
					if err != nil {
						t.Fatal(err)
					}
					_, err = f.WriteString("// preserved suffix\nlocal suffix = \"still here\"\n")
					if err != nil {
						t.Fatal(err)
					}
					if err := f.Close(); err != nil {
						t.Fatal(err)
					}
				}
			}
			data, err := os.ReadFile(profile)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(string(data), original) || !strings.HasSuffix(string(data), "// preserved suffix\nlocal suffix = \"still here\"\n") {
				t.Fatalf("profile source altered: %s", data)
			}
			after, err := os.Stat(profile)
			if err != nil || !os.SameFile(before, after) || after.Mode().Perm() != 0o640 {
				t.Fatalf("profile identity/mode changed: %v", err)
			}
			prof, err := LoadProfile(context.Background(), dir, name, nil)
			if err != nil {
				t.Fatal(err)
			}
			if want := append([]string{"Path keep"}, patterns...); !slices.Equal(prof.Ignore, want) {
				t.Fatalf("reloaded ignores=%q want %q", prof.Ignore, want)
			}
		})
	}
}

func TestConcurrentInteractiveIgnoreCreation(t *testing.T) {
	requirePkl(t)
	dir := t.TempDir()
	var wg sync.WaitGroup
	for _, rule := range []string{"Path first", "Name second"} {
		wg.Add(1)
		go func(rule string) {
			defer wg.Done()
			if _, err := AddIgnore(context.Background(), dir, "default", "", rule); err != nil {
				t.Error(err)
			}
		}(rule)
	}
	wg.Wait()
	prof, err := LoadProfile(context.Background(), dir, "default", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(prof.Ignore) != 2 || !slices.Contains(prof.Ignore, "Path first") || !slices.Contains(prof.Ignore, "Name second") {
		t.Fatalf("lost concurrent ignore: %q", prof.Ignore)
	}
}
