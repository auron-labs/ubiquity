package parity

import "testing"

func TestSSHArgumentTokenization(t *testing.T) {
	for _, tc := range []struct {
		name, args string
		code       int
	}{
		{"escaped-space", `-o BatchMode=yes -o ConnectTimeout=3 -o LogLevel\ ERROR`, 0},
		{"trailing-backslash", `-o BatchMode=yes -o ConnectTimeout=3 -o LogLevel=ERROR\`, 0},
		{"single-quotes-literal", `-o BatchMode=yes -o ConnectTimeout=3 -o 'LogLevel ERROR'`, 3},
		{"double-quotes-literal", `-o BatchMode=yes -o ConnectTimeout=3 -o "LogLevel ERROR"`, 3},
		{"unclosed-quote-literal", `-o BatchMode=yes -o ConnectTimeout=3 -o 'LogLevel=ERROR`, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kind := "file"
			if tc.code != 0 {
				kind = "absent"
			}
			RunSSH(t, Scenario{Name: tc.name, Steps: []Step{{
				Name: "argument tokenization reaches OpenSSH", Flags: []string{"-sshargs", tc.args},
				Ops: []FileOp{{Op: "write", Path: "f", Data: "payload", Side: 1}}, Expect: Expect{Code: tc.code},
				Checks: []FileCheck{{Side: 2, Path: "f", Kind: kind, Data: "payload"}},
			}}})
		})
	}
}

func TestSSHVersionedServer(t *testing.T) {
	RunSSH(t, Scenario{Name: "versioned-server", Steps: []Step{
		{Name: "select versioned executable", Flags: []string{"-addversionno"},
			Ops: []FileOp{{Op: "write", Path: "f", Data: "original", Side: 1}}, Expect: Expect{Code: 0},
			Checks: []FileCheck{{Side: 4, Path: "remote-state/server-command", Kind: "match", Data: `remote-server-[0-9]+\.[0-9]+\n$`}, {Side: 2, Path: "f", Kind: "file", Data: "original"}}},
		{Name: "disable suffix on next run", Flags: []string{"-addversionno=false"},
			Ops: []FileOp{{Op: "write", Path: "f", Data: "updated payload", Side: 1}}, Expect: Expect{Code: 0},
			Checks: []FileCheck{{Side: 4, Path: "remote-state/server-command", Kind: "match", Data: `remote-server\n$`}, {Side: 2, Path: "f", Kind: "file", Data: "updated payload"}}},
		{Name: "missing versioned executable is fatal", Flags: []string{"-addversionno", "-servercmd", "@STATE/missing-server"},
			Ops: []FileOp{{Op: "write", Path: "f", Data: "not propagated", Side: 1}}, Expect: Expect{Code: 3},
			Checks: []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "updated payload"}}},
	}})
}
