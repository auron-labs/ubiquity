//go:build qualification

package parity

import (
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/aaronflorey/unison-rs/internal/testcases"
)

// Release-only: the normal corpus does not pretend a crash was injected.
func TestQualificationCrashRecovery(t *testing.T) {
	seed := int64(1)
	if value := os.Getenv("UNISON_FAULT_SEED"); value != "" {
		var err error
		seed, err = strconv.ParseInt(value, 10, 64)
		must(t, err)
	}
	t.Logf("fault seed=%d (local client SIGKILL during propagation)", seed)
	for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
		t.Run(engine.name, func(t *testing.T) {
			base := replicaTempDir(t)
			a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
			for _, root := range []string{a, b, state} {
				must(t, os.Mkdir(root, 0o700))
			}
			for i := 0; i < 32; i++ {
				must(t, os.WriteFile(filepath.Join(a, fmt.Sprintf("payload-%02d", i)), []byte(strings.Repeat(fmt.Sprintf("%08d", i), 128*1024)), 0o600))
			}
			before := [2]map[string]string{snapshot(t, a, nil), snapshot(t, b, nil)}
			log, err := os.Create(filepath.Join(state, "crash.log"))
			must(t, err)
			defer log.Close()
			cmd := exec.Command(engine.bin, a, b, "-batch", "-ui", "text", "-dumbtty", "-confirmbigdel=false")
			cmd.Dir = state
			cmd.Env = runEnvironment(state, nil)
			cmd.Stdout = log
			cmd.Stderr = log
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			must(t, cmd.Start())
			defer func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }()
			// Wait for a real destination artifact rather than killing during startup.
			deadline := time.Now().Add(20 * time.Second)
			observed := false
			for time.Now().Before(deadline) {
				entries, err := os.ReadDir(b)
				must(t, err)
				if len(entries) > 0 {
					observed = true
					break
				}
				time.Sleep(time.Millisecond)
			}
			time.Sleep(time.Duration(rand.New(rand.NewSource(seed)).Intn(4)) * time.Millisecond)
			killErr := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			waitErr := cmd.Wait()
			if !observed || killErr != nil || waitErr == nil {
				t.Fatalf("did not inject a crash during transfer: observed=%v kill=%v wait=%v", observed, killErr, waitErr)
			}
			exit, ok := waitErr.(*exec.ExitError)
			if !ok || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
				t.Fatalf("client did not die from SIGKILL: %v", waitErr)
			}
			// Only disposable archives may bypass stale upstream lock files after SIGKILL.
			flags := []string{"-ignorelocks", "-confirmbigdel=false"}
			rerun := func() (string, int) { return runOne(t, engine.bin, a, b, state, flags) }
			output, code := rerun()
			if code != 0 {
				t.Fatalf("recovery exit=%d\n%s", code, output)
			}
			checkSyncInvariants(t, &testcases.Invariants{}, before, a, b, state, code, rerun)
		})
	}
}
