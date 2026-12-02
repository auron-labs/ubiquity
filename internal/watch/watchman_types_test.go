package watch

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestWatchmanSubscriptionIncludesDirectoriesAndLinks(t *testing.T) {
	capture := filepath.Join(t.TempDir(), "subscription.json")
	t.Setenv("UNISON_REVIEW_WM_SUBSCRIPTION", capture)
	fakeWatchman(t, `if [ "$1" = watch-project ]; then printf '%s\n' '{"watch":"/watch-root","relative_path":"subtree"}'; exit; fi
IFS= read -r request
printf '%s\n' "$request" > "$UNISON_REVIEW_WM_SUBSCRIPTION"
printf '%s\n' '{"subscribe":"unison-rs"}'
exec cat`)
	b, err := New("watchman", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	var command []any
	if err := json.Unmarshal(raw, &command); err != nil {
		t.Fatal(err)
	}
	if command[0] != "subscribe" || command[1] != "/watch-root" {
		t.Fatalf("wrong watch root: %v", command)
	}
	opts := command[3].(map[string]any)
	if opts["relative_root"] != "subtree" {
		t.Fatalf("relative root lost: %v", opts)
	}
	// Every file type, dotfiles included, except transfer temps at any depth.
	want := []any{"not", []any{"match", ".unison.*.unison.tmp", "basename", map[string]any{"includedotfiles": true}}}
	if !reflect.DeepEqual(opts["expression"], want) {
		t.Fatalf("subscription expression %v, want %v", opts["expression"], want)
	}
}

func waitWatchmanPath(t *testing.T, ch <-chan Event, path string) {
	t.Helper()
	deadline := time.After(8 * time.Second)
	for {
		select {
		case event := <-ch:
			if !event.Stale && event.Path == path {
				return
			}
		case <-deadline:
			t.Fatalf("missing Watchman notification for %s", path)
		}
	}
}

func TestWatchmanDirectoryAndLinkEvents(t *testing.T) {
	if _, err := exec.LookPath("watchman"); err != nil {
		t.Skip("watchman not installed")
	}
	root := t.TempDir()
	unwatchAfter(t, root)
	b, err := New("watchman", root)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err := os.Mkdir(filepath.Join(root, "empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	waitWatchmanPath(t, b.Events(), "empty")
	if err := os.Symlink("missing-target", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	waitWatchmanPath(t, b.Events(), "link")
	os.Remove(filepath.Join(root, "link"))
	waitWatchmanPath(t, b.Events(), "link")
	os.Remove(filepath.Join(root, "empty"))
	waitWatchmanPath(t, b.Events(), "empty")
}

// unwatchAfter removes the test's watch-project roots from the shared
// Watchman daemon, which otherwise keeps them after the directories go.
func unwatchAfter(t *testing.T, roots ...string) {
	t.Cleanup(func() {
		for _, root := range roots {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			if out, err := exec.CommandContext(ctx, "watchman", "watch-del", root).CombinedOutput(); err != nil {
				t.Logf("watchman watch-del %s: %v: %s", root, err, out)
			}
			cancel()
		}
	})
}
