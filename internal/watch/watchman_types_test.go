package watch

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func matchesSubscription(t *testing.T, value any, kind, name string) bool {
	t.Helper()
	expr := value.([]any)
	switch expr[0] {
	case "allof":
		for _, child := range expr[1:] {
			if !matchesSubscription(t, child, kind, name) {
				return false
			}
		}
		return true
	case "not":
		return !matchesSubscription(t, expr[1], kind, name)
	case "type":
		return kind == expr[1].(string)
	case "match":
		if len(expr) > 2 && expr[2] == "basename" {
			name = filepath.Base(name)
		}
		ok, err := filepath.Match(expr[1].(string), name)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	default:
		t.Fatalf("unsupported protocol expression %v", expr)
		return false
	}
}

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
	for _, kind := range []string{"f", "d", "l"} {
		if !matchesSubscription(t, opts["expression"], kind, "ordinary") {
			t.Errorf("subscription excludes %s", kind)
		}
	}
	if matchesSubscription(t, opts["expression"], "f", "nested/.unison.file.hash.unison.tmp") {
		t.Fatal("subscription includes a transfer temp")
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
