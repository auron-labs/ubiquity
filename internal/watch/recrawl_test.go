package watch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestWatchmanFreshInstanceAndWarningsRequireRescan(t *testing.T) {
	for _, field := range []string{`"is_fresh_instance":true`, `"warning":"Recrawled this watch"`} {
		b := &watchmanBackend{out: make(chan Event, 5), done: make(chan struct{})}
		b.readStream(json.NewDecoder(strings.NewReader(`{"subscription":"unison-rs","files":[],` + field + `}`)))
		select {
		case event := <-b.out:
			if !event.Stale {
				t.Fatal("recrawl was not stale")
			}
		default:
			t.Fatalf("empty recrawl emitted no rescan: %s", field)
		}
	}
}

func TestWatchmanProtocolErrorReconnects(t *testing.T) {
	counter := filepath.Join(t.TempDir(), "connections")
	t.Setenv("UNISON_REVIEW_WM_COUNTER", counter)
	fakeWatchman(t, `if [ "$1" = watch-project ]; then
 n=0; if [ -f "$UNISON_REVIEW_WM_COUNTER" ]; then n=$(cat "$UNISON_REVIEW_WM_COUNTER"); fi
 n=$((n+1)); printf '%s\n' "$n" > "$UNISON_REVIEW_WM_COUNTER"
 printf '%s\n' '{"watch":"/fake"}'; exit
fi
read request
printf '%s\n' '{"subscribe":"unison-rs"}' '{"error":"subscription lost"}'
exec cat`)
	b, err := New("watchman", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	select {
	case event := <-b.Events():
		if !event.Stale {
			t.Fatal("protocol failure did not require rescan")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("protocol error was ignored on live stream")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		data, _ := os.ReadFile(counter)
		n, _ := strconv.Atoi(strings.TrimSpace(string(data)))
		if n >= 2 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("watchman did not re-establish its subscription")
}
