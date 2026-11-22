package watch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeWatchman(t *testing.T, script string) {
	t.Helper()
	t.Setenv("WATCHMAN_SOCK", "")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "watchman"), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

func TestWatchmanStartupReportsWatchProjectFailure(t *testing.T) {
	fakeWatchman(t, `printf '%s\n' '{"error":"permission denied"}'`)
	b, err := New("watchman", t.TempDir())
	if b != nil {
		b.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("expected actionable initialization error, got %v", err)
	}
}

func TestWatchmanStartupReportsSubscriptionFailure(t *testing.T) {
	fakeWatchman(t, `if [ "$1" = watch-project ]; then printf '%s\n' '{"watch":"/fake"}'; exit; fi
read request
printf '%s\n' '{"error":"bad subscription"}'`)
	b, err := New("watchman", t.TempDir())
	if b != nil {
		b.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "bad subscription") {
		t.Fatalf("expected subscription error, got %v", err)
	}
}

func TestWatchmanStartupPreservesBufferedEvents(t *testing.T) {
	fakeWatchman(t, `if [ "$1" = watch-project ]; then printf '%s\n' '{"watch":"/fake"}'; exit; fi
read request
printf '%s\n' '{"subscribe":"unison-rs"}' '{"subscription":"unison-rs","files":["after-ack.txt"]}'
exec cat`)
	b, err := New("watchman", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	waitEvent(t, b.Events(), "after-ack.txt")
}
