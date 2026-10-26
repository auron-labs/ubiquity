package parity

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// Keep the foreground job in a separate process group with a live parent:
// orphan process groups ignore SIGTSTP, including those made by a bare PTY.
const suspendSupervisor = `#!/usr/bin/python3
import os, signal, sys, termios, time
signal.signal(signal.SIGTTOU, signal.SIG_IGN)
pid = os.fork()
if pid == 0:
    os.setpgid(0, 0)
    os.tcsetpgrp(0, os.getpid())
    os.execv(sys.argv[1], sys.argv[1:])
with open('jobpid', 'w') as f:
    f.write(str(pid))
count = 0
while True:
    _, status = os.waitpid(pid, os.WUNTRACED)
    if not os.WIFSTOPPED(status):
        os.tcsetpgrp(0, os.getpgrp())
        sys.exit(os.waitstatus_to_exitcode(status))
    count += 1
    flags = termios.tcgetattr(0)[3]
    with open('stops', 'a') as f:
        f.write(str(os.WSTOPSIG(status)) + ' ' + str(bool(flags & termios.ICANON)) + ' ' + str(bool(flags & termios.ECHO)) + '\n')
    os.killpg(pid, signal.SIGCONT)
    if '-dumbtty=false' in sys.argv:
        until = time.monotonic() + 2
        while termios.tcgetattr(0)[3] & termios.ICANON:
            if time.monotonic() > until:
                os.kill(pid, signal.SIGKILL)
                raise RuntimeError('terminal did not resume immediate input')
            time.sleep(.01)
    print('JOB_RESUMED_' + str(count), flush=True)
`

func TestTerminalSuspendResume(t *testing.T) {
	for _, dumb := range []string{"true", "false"} {
		for _, chooser := range []bool{false, true} {
			for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
				t.Run(dumb+"/chooser-"+strconv.FormatBool(chooser)+"/"+engine.name, func(t *testing.T) {
					a, b, state, _, _, _ := matchingFixture(t, engine.bin, engine.name, false)
					wrapper := filepath.Join(state, "supervisor")
					must(t, os.WriteFile(wrapper, []byte(suspendSupervisor), 0o700))
					s := newTerminal(t)
					t.Cleanup(func() {
						if t.Failed() {
							t.Logf("terminal: %s", s.command("text", "--full"))
							data, _ := os.ReadFile(filepath.Join(state, "stops"))
							t.Logf("stops: %s", data)
						}
					})
					args := []string{engine.bin, a, b}
					if chooser {
						prepareProfiles(t, &ProfileFixture{Reference: "root = @A\nroot = @B\nkey = 7\nlabel = Suspend profile\n", Port: "roots = new Listing {\n\"@A\"\n\"@B\"\n}\nkey = \"7\"\nlabel = \"Suspend profile\"\n"}, a, b, state)
						for _, ext := range []string{"prf", "pkl"} {
							must(t, os.Rename(filepath.Join(state, "default."+ext), filepath.Join(state, "chooser."+ext)))
						}
						args = []string{engine.bin, "-i"}
					}
					args = append(args, "-ui", "text", "-dumbtty="+dumb, "-color=false", "-confirmmerge=false", "-merge", "Name 02-merge -> printf merged > NEW")
					s.run(wrapper, state, args...)
					stops := 0
					suspend := func() {
						stops++
						s.command("write", "\x1a")
						s.wait("JOB_RESUMED_" + strconv.Itoa(stops))
					}
					if chooser {
						s.wait(`7\s*:\s*chooser\s+Suspend profile`)
						suspend()
						key := "7"
						if dumb == "true" {
							key += "\n"
						}
						s.command("write", key)
					}
					s.wait("\\[\\]")
					suspend()
					suspend()
					keys := ">g"
					if dumb == "true" {
						keys = ">\ng\n"
					}
					s.command("write", keys)
					s.wait("Synchronization complete")
					data, err := os.ReadFile(filepath.Join(state, "stops"))
					must(t, err)
					if string(data) != strings.Repeat("20 True True\n", stops) {
						t.Errorf("stop signal/cooked terminal=%q", data)
					}
					checkFiles(t, []FileCheck{{Side: 2, Path: "00-current", Kind: "file", Data: "cur-left"}}, a, b, state)
				})
			}
		}
	}
}

func TestTerminalContinueDuringPager(t *testing.T) {
	for _, dumb := range []string{"true", "false"} {
		for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
			t.Run(dumb+"/"+engine.name, func(t *testing.T) {
				a, b, state := terminalFixture(t, engine.bin)
				wrapper, pager := filepath.Join(state, "supervisor"), filepath.Join(state, "pager")
				must(t, os.WriteFile(wrapper, []byte(suspendSupervisor), 0o700))
				must(t, os.WriteFile(pager, []byte(`#!/usr/bin/python3
import os, sys, termios, time
sys.stdin.read()
fd = os.open('/dev/tty', os.O_RDWR)
print('PAGER_READY', flush=True)
with open(sys.argv[0] + '.flags', 'w', buffering=1) as f:
    until = time.monotonic() + .3
    checked = False
    while not os.path.exists(sys.argv[0] + '.release'):
        flags = termios.tcgetattr(fd)[3]
        f.write(str(bool(flags & termios.ICANON)) + ' ' + str(bool(flags & termios.ECHO)) + '\n')
        if not checked and time.monotonic() > until:
            print('PAGER_CHECKED', flush=True)
            checked = True
        time.sleep(.01)
print('PAGER_DONE', flush=True)
`), 0o700))
				s := newTerminal(t)
				s.run("/usr/bin/env", state, "PAGER="+pager, wrapper, engine.bin, a, b, "-ui", "text", "-dumbtty="+dumb, "-color=false", "-diff", "printf DIFF_TEXT")
				s.wait("\\[\\]")
				key := "d"
				if dumb == "true" {
					key += "\n"
				}
				s.command("write", key)
				s.wait("PAGER_READY")
				data, err := os.ReadFile(filepath.Join(state, "jobpid"))
				must(t, err)
				pid, err := strconv.Atoi(string(data))
				must(t, err)
				must(t, syscall.Kill(pid, syscall.SIGCONT))
				s.wait("PAGER_CHECKED")
				must(t, os.WriteFile(pager+".release", nil, 0o600))
				s.wait("PAGER_DONE")
				data, err = os.ReadFile(pager + ".flags")
				must(t, err)
				for _, flags := range strings.Split(strings.TrimSpace(string(data)), "\n") {
					if flags != "True True" {
						t.Fatalf("pager terminal changed on continue: %q", data)
					}
				}
				keys := ">g"
				if dumb == "true" {
					keys = ">\ng\n"
				}
				s.command("write", keys)
				s.wait("Synchronization complete")
				checkFiles(t, []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "left changed"}}, a, b, state)
			})
		}
	}
}
