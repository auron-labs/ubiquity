package parity

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/aaronflorey/unison-rs/internal/watch"
)

// Each run owns its daemon, runtime directory and configuration, never a user's service.
func startWatchmanRS(t *testing.T, bin string) {
	t.Helper()
	bin, err := filepath.Abs(bin)
	must(t, err)
	base, err := os.MkdirTemp("", "unison-wm-") //nolint:usetesting // WATCHMAN_SOCK must stay under the unix socket sun_path limit
	must(t, err)
	t.Cleanup(func() { os.RemoveAll(base) })
	socket := filepath.Join(base, "runtime", "sock") // Watchman must create its managed directory.
	config := filepath.Join(base, "config.json")
	must(t, os.WriteFile(config, []byte("{}"), 0o600))
	t.Setenv("WATCHMAN_SOCK", socket)
	t.Setenv("WATCHMAN_CONFIG_FILE", config)
	t.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd := exec.Command(bin, "--foreground", "--no-save-state", "--unix-listener-path="+socket)
	var output repeatOutput
	cmd.Stdout, cmd.Stderr = &output, &output
	must(t, cmd.Start())
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	finished := false
	t.Cleanup(func() {
		if !finished {
			_ = cmd.Process.Kill()
			<-done //nolint:errcheck // reap cmd.Wait() after kill
		}
		t.Logf("watchman-rs diagnostics:\n%s", output.String())
	})
	deadline := time.After(10 * time.Second)
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			finished = true
			t.Fatalf("watchman-rs exited before startup: %v\n%s", err, output.String())
		case <-deadline:
			t.Fatalf("watchman-rs socket not ready\n%s", output.String())
		case <-ticker.C:
			if _, err := os.Stat(socket); err == nil {
				return
			}
		}
	}
}

func checkWatchmanRSEvents(t *testing.T) {
	root := t.TempDir()
	b, err := watch.New("watchman", root)
	must(t, err)
	defer b.Close()
	wait := func(path string) {
		t.Helper()
		deadline := time.After(8 * time.Second)
		for {
			select {
			case ev, ok := <-b.Events():
				if !ok {
					t.Fatal("Watchman event stream closed")
				}
				if !ev.Stale && ev.Path == path {
					return
				}
			case <-deadline:
				t.Fatalf("no watchman-rs notification for %s", path)
			}
		}
	}
	must(t, os.Mkdir(filepath.Join(root, "empty"), 0o700))
	wait("empty")
	must(t, os.Symlink("missing", filepath.Join(root, "link")))
	wait("link")
	must(t, os.Remove(filepath.Join(root, "link")))
	wait("link")
	must(t, os.Remove(filepath.Join(root, "empty")))
	wait("empty")
}
