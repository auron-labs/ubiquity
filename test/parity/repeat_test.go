package parity

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

type repeatOutput struct {
	mu   sync.Mutex
	data bytes.Buffer
}

func (b *repeatOutput) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.data.Write(p)
}
func (b *repeatOutput) String() string { b.mu.Lock(); defer b.mu.Unlock(); return b.data.String() }

// Exercise the actual executable's scheduler, including CLI-to-daemon wiring.
// Loopback SSH is covered separately; these processes own only temporary roots.
func runRepeating(t *testing.T, bin string, flags []string, mmapWrite bool) map[string]string {
	t.Helper()
	base := t.TempDir()
	a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
	for _, dir := range []string{a, b, state} {
		must(t, os.MkdirAll(dir, 0o700))
	}
	applyOp(t, a, FileOp{Op: "write", Path: "f", Data: "seed", Mtime: 1000})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	args := append([]string{a, b, "-batch", "-dumbtty", "-ui", "text"}, flags...)
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = state
	cmd.Env = runEnvironment(state, flags)
	cmd.WaitDelay = time.Second
	var output repeatOutput
	cmd.Stdout, cmd.Stderr = &output, &output
	must(t, cmd.Start())
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	finished := false
	defer func() {
		if !finished {
			cancel()
			<-done //nolint:errcheck // reap cmd.Wait() after cancel
		}
	}()
	wait := func(description string, ready func() bool) {
		deadline := time.NewTimer(12 * time.Second)
		defer deadline.Stop()
		ticker := time.NewTicker(25 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case err := <-done:
				finished = true
				t.Fatalf("repeat process exited before %s: %v\n%s", description, err, output.String())
			case <-deadline.C:
				t.Fatalf("repeat process did not reach %s", description)
			case <-ticker.C:
				if ready() {
					return
				}
			}
		}
	}
	waitFile := func(want string) {
		wait("file content "+want, func() bool {
			data, err := os.ReadFile(filepath.Join(b, "f"))
			return err == nil && string(data) == want
		})
	}
	waitFile("seed")
	if mmapWrite {
		// mmap bypasses inotify; keep the FD open so no close-write event helps.
		f, err := os.OpenFile(filepath.Join(a, "f"), os.O_RDWR, 0)
		must(t, err)
		defer f.Close()
		data, err := unix.Mmap(int(f.Fd()), 0, 4, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
		must(t, err)
		defer func() { _ = unix.Munmap(data) }()
		copy(data, "tick")
		must(t, unix.Msync(data, unix.MS_SYNC))
		waitFile("tick")
		wait("periodic safety rescan", func() bool { return strings.Contains(output.String(), "trigger=rescan") })
	} else {
		applyOp(t, a, FileOp{Op: "write", Path: "f", Data: "changed after startup"})
		waitFile("changed after startup")
	}
	must(t, cmd.Process.Signal(os.Interrupt))
	select {
	case <-done: //nolint:errcheck // process exited as signaled; wait error expected
		finished = true
	case <-time.After(5 * time.Second):
		t.Fatal("repeat process did not stop after interrupt")
	}
	return snapshot(t, b, nil)
}

func TestRepeatParity(t *testing.T) {
	flags := []string{"-repeat", "1", "-retry", "2"}
	a, b := runRepeating(t, refBin(t), flags, false), runRepeating(t, goBin(t), flags, false)
	if a["f"] != b["f"] {
		t.Fatalf("repeated sync differs: ref=%v go=%v", a, b)
	}
}

func TestPortDaemonConfig(t *testing.T) {
	if bin := os.Getenv("UNISON_WATCHMAN_BIN"); bin != "" {
		t.Run("watchman-rs", func(t *testing.T) {
			startWatchmanRS(t, bin)
			t.Run("events", checkWatchmanRSEvents)
			t.Run("event-driven-sync", func(t *testing.T) {
				reference := runRepeating(t, refBin(t), []string{"-repeat", "1"}, false)
				port := runRepeating(t, goBin(t), []string{"-daemon", "-watchBackend", "watchman", "-watchScanInterval", "0"}, false)
				if reference["f"] != port["f"] {
					t.Fatalf("watchman-rs sync differs from reference polling: ref=%v port=%v", reference, port)
				}
			})
			t.Run("safety-rescan", func(t *testing.T) {
				runRepeating(t, goBin(t), []string{"-daemon", "-watchBackend", "watchman", "-watchScanInterval", "1"}, true)
			})
		})
	}
	for _, tc := range []struct {
		flags     []string
		mmapWrite bool
	}{
		{[]string{"-daemon", "-repeat", "1", "-watchBackend", "none", "-watchScanInterval", "0"}, false},
		{[]string{"-daemon", "-watchBackend", "fsnotify", "-watchScanInterval", "0"}, false},
		{[]string{"-daemon", "-watchBackend", "fsnotify", "-watchScanInterval", "1"}, true},
	} {
		t.Run(strings.Join(tc.flags, " "), func(t *testing.T) { runRepeating(t, goBin(t), tc.flags, tc.mmapWrite) })
	}
}
