package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPreferenceFileActionsPreserveOrder(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"outer":       "\xef\xbb\xbf# header\r\nforce = older\r\nignore = Name first\r\nsource nested\\ file\ninclude chosen\ninclude? absent\nsource? absent\nignore = Name last",
		"nested file": "ignore = Name middle\nforce = newer",
		"chosen":      "force = exact",
		"chosen.prf":  "force = wrong-suffix",
		"second.prf":  "force = final\nmaxthreads = 0x7\nfastcheck = unexpected",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p, err := Parse([]string{"-ignore", "Name before", "-source", "outer", "-force", "cli", "-include", "second", "-ignore", "Name after", "-batch"})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.ExpandFiles(dir); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string][]string{
		"ignore": {"Name before", "Name first", "Name middle", "Name last", "Name after"},
		"force":  {"older", "newer", "exact", "cli", "final"},
		"batch":  {"true"}, "maxthreads": {"0x7"}, "fastcheck": {"false"},
	} {
		if !reflect.DeepEqual(p.Overrides[key], want) {
			t.Errorf("%s = %q, want %q", key, p.Overrides[key], want)
		}
	}
}

func TestPreferenceFileErrors(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{"version = true", "not a profile preference"},
		{"links-aux = true", "not a profile preference"},
		{"unknown = true", "not a profile preference"},
		{"batch = yes", "expects a boolean"},
		{"maxthreads = nope", "expects an integer"},
		{"force newer", "no '='"},
		{" source nested", "no '='"},
		{"source too many words", "garbled include"},
		{"source missing", "included from"},
		{"source fragment", "recursive preference include"},
	} {
		t.Run(tc.text, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "fragment"), []byte(tc.text), 0o600); err != nil {
				t.Fatal(err)
			}
			p, err := Parse([]string{"-source", "fragment"})
			if err != nil {
				t.Fatal(err)
			}
			if err := p.ExpandFiles(dir); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestOptionalPreferenceFileDoesNotHideReadErrors(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "directory"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fragment"), []byte("source? directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := Parse([]string{"-source", "fragment"})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.ExpandFiles(dir); err == nil {
		t.Fatal("optional directive hid an error after opening the file")
	}
}
