package parity

import "testing"

func TestConnectionOnlyMode(t *testing.T) {
	for _, l := range lanes {
		for _, quiet := range []string{"", "terse", "silent", "contactquietly"} {
			name := quiet
			if name == "" {
				name = "normal"
			}
			t.Run(l.name+"/"+name, func(t *testing.T) {
				flags := []string{"-testserver=false", "-testServer", "-showarchive", "-mountpoint", "missing"}
				syncFlags := []string{"-testserver", "-testserver=false"}
				restartFlags := []string{"-testServer=false"}
				if quiet != "" {
					flags = append(flags, "-"+quiet)
					syncFlags = append(syncFlags, "-"+quiet)
					restartFlags = append(restartFlags, "-"+quiet)
				}
				syncOutput := []OutputCheck{{Pattern: "Contacting server", Absent: quiet != ""}}
				checks := []OutputCheck{{Pattern: "Contacting server", Absent: quiet != ""}, {Pattern: "Connected \\[", Absent: !l.remote || quiet != ""}, {Pattern: "Archive name is", Absent: true}, {Pattern: "No archive", Absent: true}}
				s := Scenario{Name: "connection-only", Init: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "original"}, {Op: "write", Side: 1, Path: "keep", Data: "keep"}}, Steps: []Step{
					{Name: "connect without creating history or copying", Flags: flags, Expect: Expect{Code: 0, Items: new(0)}, Checks: []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "original"}, {Side: 2, Path: "f", Kind: "absent"}, {Side: 4, Path: "db", Kind: "absent"}}, OutputChecks: checks},
					{Name: "false restores synchronization", Flags: syncFlags, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "original"}}, OutputChecks: syncOutput},
					{Name: "existing history remains unused", Flags: append(append([]string{}, flags...), "-repeat", "invalid"), Ops: []FileOp{{Op: "rm", Side: 1, Path: "f"}}, Expect: Expect{Code: 0, Items: new(0)}, Checks: []FileCheck{{Side: 1, Path: "f", Kind: "absent"}, {Side: 2, Path: "f", Kind: "file", Data: "original"}}, OutputChecks: checks},
					{Name: "normal restart retains deletion history", Flags: restartFlags, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 1, Path: "f", Kind: "absent"}, {Side: 2, Path: "f", Kind: "absent"}, {Side: 2, Path: "keep", Kind: "file", Data: "keep"}}, OutputChecks: syncOutput},
				}}
				l.run(t, s)
			})
		}
	}
}

func TestConnectionOnlyValidation(t *testing.T) {
	for _, l := range lanes {
		t.Run(l.name, func(t *testing.T) {
			s := Scenario{Name: "invalid connection alias", Init: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "original"}}, Steps: []Step{{Name: "validate before exiting", Flags: []string{"-testserver", "-rootalias", "broken"}, Expect: Expect{Code: 3, Items: new(0)}, Checks: []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "original"}, {Side: 2, Path: "f", Kind: "absent"}, {Side: 4, Path: "db", Kind: "absent"}}}}}
			l.run(t, s)
		})
	}
}

func TestConnectionOnlyFailedServer(t *testing.T) {
	sshLane.run(t, Scenario{Name: "failed connection-only server", Init: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "original"}}, Steps: []Step{{Name: "failed server cannot sync", Flags: []string{"-testserver", "-servercmd", "false"}, Expect: Expect{Code: 3, Items: new(0)}, Checks: []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "original"}, {Side: 2, Path: "f", Kind: "absent"}, {Side: 4, Path: "db", Kind: "absent"}}}}})
}

func TestListenWithoutSocket(t *testing.T) {
	for _, l := range lanes {
		t.Run(l.name, func(t *testing.T) {
			s := Scenario{Name: "socket listener inactive", Steps: []Step{{Name: "ordinary sync", Flags: []string{"-listen", "127.0.0.1"}, Ops: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "copied"}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "copied"}}}}}
			l.run(t, s)
		})
	}
}
