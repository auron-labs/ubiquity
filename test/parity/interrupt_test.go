package parity

import (
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// interruptRun signals a synchronization once it has started transferring,
// then runs it again to completion.
func interruptRun(t *testing.T, bin string, sig os.Signal) {
	t.Helper()
	a, b, st := t.TempDir(), t.TempDir(), t.TempDir()
	for i := range 600 {
		must(t, os.WriteFile(filepath.Join(a, fmt.Sprintf("f%05d", i)), []byte("data"), 0o644))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	// The rerun copies the rest, so it is bounded by the test's deadline
	// rather than runOne's shorter one.
	command := func(output *repeatOutput) *exec.Cmd {
		cmd := exec.CommandContext(ctx, bin, a, b, "-batch", "-dumbtty", "-ui", "text")
		cmd.Dir, cmd.Env = st, runEnvironment(st, nil)
		cmd.Stdout, cmd.Stderr = output, output
		return cmd
	}
	var output, rerun repeatOutput
	cmd := command(&output)
	must(t, cmd.Start())
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for started := false; !started; {
		select {
		case err := <-done:
			t.Fatalf("exited before it could be signalled: %v\n%s", err, output.String())
		case <-time.After(2 * time.Millisecond):
			entries, err := os.ReadDir(b)
			must(t, err)
			started = len(entries) >= 20
		}
	}
	must(t, cmd.Process.Signal(sig))
	err := <-done
	if code := cmd.ProcessState.ExitCode(); code != 3 {
		t.Fatalf("exit %d after %v: %v\n%s", code, sig, err, output.String())
	}
	for _, want := range []string{"Synchronization incomplete", "not started)", "Terminated!"} {
		if !strings.Contains(output.String(), want) {
			t.Fatalf("output after %v lacks %q\n%s", sig, want, output.String())
		}
	}
	if err := command(&rerun).Run(); err != nil {
		t.Fatalf("rerun: %v\n%s", err, rerun.String())
	}
	if !maps.Equal(snapshot(t, a, nil), snapshot(t, b, nil)) {
		t.Fatal("replicas differ after the rerun")
	}
}

func TestInterruptParity(t *testing.T) {
	for _, sig := range []os.Signal{os.Interrupt, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			t.Run("reference", func(t *testing.T) { interruptRun(t, refBin(t), sig) })
			t.Run("port", func(t *testing.T) { interruptRun(t, goBin(t), sig) })
		})
	}
}
