package session

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/trace"
)

func TestActionLogLifecycle(t *testing.T) {
	for _, silent := range []bool{false, true} {
		t.Run(map[bool]string{false: "normal", true: "silent"}[silent], func(t *testing.T) {
			a, b, state := setup(t)
			ov := map[string]string{"logfile": "actions.log", "confirmbigdel": "false"}
			if silent {
				ov["silent"] = "true"
			}
			writeFile(t, filepath.Join(a, "f"), "original")
			if code, out := runSync(t, a, b, state, ov); code != 0 {
				t.Fatal(code, out)
			}
			path := filepath.Join(state, "actions.log")
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"Roots:\n  " + a + "\n  " + b, "[BGN] Copying f from " + a + " to " + b, "[END] Copying f", "finished propagating changes", "Synchronization complete"} {
				if !strings.Contains(string(data), want) {
					t.Fatalf("missing %q in %s", want, data)
				}
			}
			if code, out := runSync(t, a, b, state, ov); code != 0 {
				t.Fatal(code, out)
			}
			data, _ = os.ReadFile(path)
			if strings.Count(string(data), "log started at") != 2 || strings.Count(string(data), "Synchronization complete") != 1 {
				t.Fatalf("no-op log %s", data)
			}
			writeFile(t, filepath.Join(a, "f"), "updated content")
			if code, out := runSync(t, a, b, state, ov); code != 0 {
				t.Fatal(code, out)
			}
			if err := os.Remove(filepath.Join(a, "f")); err != nil {
				t.Fatal(err)
			}
			if code, out := runSync(t, a, b, state, ov); code != 0 {
				t.Fatal(code, out)
			}
			data, _ = os.ReadFile(path)
			for _, want := range []string{"[BGN] Updating file f", "[END] Updating file f", "[BGN] Deleting f from " + b, "[END] Deleting f"} {
				if !strings.Contains(string(data), want) {
					t.Fatalf("missing %q in %s", want, data)
				}
			}
		})
	}
}

func TestLogOpenFailurePrecedesPropagation(t *testing.T) {
	a, b, state := setup(t)
	writeFile(t, filepath.Join(a, "f"), "original")
	logger := trace.New(state, io.Discard)
	defer logger.Close()
	ctx := trace.WithLogger(context.Background(), logger)
	if _, err := Load(ctx, state, []string{a, b}, prefs.CliOverrides{"batch": {"true"}, "logfile": {"missing/actions.log"}}); err == nil || !strings.Contains(err.Error(), "getLogch") {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(b, "f")); !os.IsNotExist(err) {
		t.Fatalf("destination modified: %v", err)
	}
	if code, out := runSync(t, a, b, state, map[string]string{"log": "false", "logfile": "missing/actions.log"}); code != 0 || !strings.Contains(out, "[BGN] Copying f") {
		t.Fatal(code, out)
	}
}
