package watch

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWatchmanSocketReconnectsAndCloses(t *testing.T) {
	fakeWatchman(t, `if [ "$1" = watch-project ]; then printf '%s\n' '{"watch":"/fake"}'; else exit 22; fi`)
	// Keep the Unix socket path short even with long Go test temp paths.
	dir, err := os.MkdirTemp("", "unison-sock-") //nolint:usetesting // t.TempDir() paths exceed the unix socket sun_path limit
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	socket := filepath.Join(dir, "sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if err := listener.(*net.UnixListener).SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WATCHMAN_SOCK", socket)
	done := make(chan error, 1)
	go func() {
		for attempt := range 2 {
			conn, err := listener.Accept()
			if err != nil {
				done <- err
				return
			}
			if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
				conn.Close()
				done <- err
				return
			}
			var request []json.RawMessage
			if err := json.NewDecoder(conn).Decode(&request); err != nil {
				conn.Close()
				done <- err
				return
			}
			if len(request) != 4 || string(request[0]) != `"subscribe"` {
				conn.Close()
				done <- fmt.Errorf("unexpected subscription: %s", request)
				return
			}
			payload := "{\"subscribe\":\"unison-rs\"}\n"
			if attempt == 0 {
				payload += "{\"error\":\"subscription lost\"}\n"
			} else {
				payload += "{\"subscription\":\"unison-rs\",\"files\":[\"after-reconnect\"]}\n"
			}
			if _, err := io.WriteString(conn, payload); err != nil {
				conn.Close()
				done <- err
				return
			}
			if attempt == 0 {
				conn.Close()
				continue
			}
			_, err = conn.Read(make([]byte, 1))
			conn.Close()
			if !errors.Is(err, io.EOF) {
				done <- fmt.Errorf("socket not closed cleanly: %w", err)
				return
			}
		}
		done <- nil
	}()
	b, err := New("watchman", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if b != nil {
			b.Close()
		}
	})
	select {
	case event := <-b.Events():
		if !event.Stale {
			t.Fatalf("protocol error did not request rescan: %+v", event)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no rescan on lost subscription")
	}
	waitWatchmanPath(t, b.Events(), "after-reconnect")
	b.Close()
	b = nil
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
