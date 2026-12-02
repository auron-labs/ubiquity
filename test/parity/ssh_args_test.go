package parity

import "testing"

func TestSSHServerCommandArguments(t *testing.T) {
	sshLane.run(t, Scenario{Name: "server-command-argv", Steps: []Step{{
		Name:  "wrapper receives source ordering and literal quote tokens",
		Flags: []string{"-sshcmd", "@SSH", "-servercmd", "env PARITY_SERVER_MARKER='two words' @SERVER"},
		Ops:   []FileOp{{Op: "write", Path: "f", Data: "payload", Side: 1}}, Expect: Expect{Code: 0},
		Checks: []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "payload"}, {Side: 4, Path: "ssh-client.args", Kind: "match", Data: "^localhost\\n-e\\nnone\\n-o\\nBatchMode=yes\\n-o\\nConnectTimeout=5\\nenv\\nPARITY_SERVER_MARKER='two\\nwords'\\n[^\\n]+/remote-server\\n-server\\n"}},
	}}})
}

func TestSSHServerCommandLanguage(t *testing.T) {
	for _, tc := range []struct {
		name, command string
		code          int
		versioned     bool
	}{
		{"arguments", "env PARITY_SERVER_MARKER=enabled @SERVER", 0, false},
		{"quoted-value", "env PARITY_SERVER_MARKER='two words' @SERVER", 0, false},
		{"quoted-path", "'@SERVER'", 0, false},
		{"whitespace", "  @SERVER  ", 0, false},
		{"successful-condition", "test 4 = 4 && @SERVER", 0, false},
		{"failed-condition", "test 4 = 5 && @SERVER", 3, false},
		{"escaped-space-consumed", `env PARITY_SERVER_MARKER=two\ words @SERVER`, 3, false},
		{"double-escaped-space", `env PARITY_SERVER_MARKER=two\\ words @SERVER`, 0, false},
		{"trailing-backslash", `@SERVER\`, 0, false},
		{"unclosed-quote", "'@SERVER", 3, false},
		{"versioned-command", "env PARITY_SERVER_MARKER=enabled @SERVER", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			flags := []string{"-servercmd", tc.command}
			kind := "absent"
			if tc.code == 0 {
				kind = "file"
			}
			if tc.versioned {
				flags = append(flags, "-addversionno")
			}
			sshLane.run(t, Scenario{Name: tc.name, Steps: []Step{{
				Name: "execute configured command through remote shell", Flags: flags,
				Ops: []FileOp{{Op: "write", Path: "f", Data: "payload", Side: 1}}, Expect: Expect{Code: tc.code},
				Checks: []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "payload"}, {Side: 2, Path: "f", Kind: kind, Data: "payload"}},
			}}})
		})
	}
}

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
			sshLane.run(t, Scenario{Name: tc.name, Steps: []Step{{
				Name: "argument tokenization reaches OpenSSH", Flags: []string{"-sshargs", tc.args},
				Ops: []FileOp{{Op: "write", Path: "f", Data: "payload", Side: 1}}, Expect: Expect{Code: tc.code},
				Checks: []FileCheck{{Side: 2, Path: "f", Kind: kind, Data: "payload"}},
			}}})
		})
	}
}

func TestSSHVersionedServer(t *testing.T) {
	sshLane.run(t, Scenario{Name: "versioned-server", Steps: []Step{
		{
			Name: "select versioned executable", Flags: []string{"-addversionno"},
			Ops: []FileOp{{Op: "write", Path: "f", Data: "original", Side: 1}}, Expect: Expect{Code: 0},
			Checks: []FileCheck{{Side: 4, Path: "remote-state/server-command", Kind: "match", Data: `remote-server-[0-9]+\.[0-9]+\n$`}, {Side: 2, Path: "f", Kind: "file", Data: "original"}},
		},
		{
			Name: "disable suffix on next run", Flags: []string{"-addversionno=false"},
			Ops: []FileOp{{Op: "write", Path: "f", Data: "updated payload", Side: 1}}, Expect: Expect{Code: 0},
			Checks: []FileCheck{{Side: 4, Path: "remote-state/server-command", Kind: "match", Data: `remote-server\n$`}, {Side: 2, Path: "f", Kind: "file", Data: "updated payload"}},
		},
		{
			Name: "missing versioned executable is fatal", Flags: []string{"-addversionno", "-servercmd", "@STATE/missing-server"},
			Ops: []FileOp{{Op: "write", Path: "f", Data: "not propagated", Side: 1}}, Expect: Expect{Code: 3},
			Checks: []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "updated payload"}},
		},
	}})
}
