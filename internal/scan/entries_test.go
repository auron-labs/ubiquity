package scan

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/pred"
)

// Ignored entries and non-temporary dotfiles make a directory non-empty;
// transfer temporaries do not.
func TestTreeReportsDirectoryEntries(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"ignored", "temp", "empty"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"ignored/skip", "temp/.unison.x.0.unison.tmp"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	matcher, err := pred.NewMatcher([]string{"Name skip"}, core.CaseSensitive)
	if err != nil {
		t.Fatal(err)
	}
	snap, _, err := Tree(root, nil, &Options{Ignore: matcher})
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{"": true, "ignored": true, "temp": false, "empty": false} {
		if got := snap[path].HasEntries; got != want {
			t.Errorf("%q HasEntries = %v, want %v", path, got, want)
		}
	}
	if snap["ignored/skip"] != nil {
		t.Error("ignored entry was scanned")
	}
}
