package replica

import (
	"encoding/json"
	"errors"
	"os/exec"
	"testing"
	"time"
)

func TestEarlyStreamCloseReleasesConnection(t *testing.T) {
	cmd := exec.Command("cat")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill() }()
	s := &SSH{canon: "test", cmd: cmd, stdin: in, enc: json.NewEncoder(in), dec: json.NewDecoder(out), stderr: &capBuf{max: 100}}
	s.mu.Lock()
	reader := &sshReader{s: s, id: 1, buf: []byte("unconsumed data")}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := s.rpc("ping", nil)
		if err == nil {
			done <- errors.New("closed connection accepted request")
			return
		}
		done <- s.Close()
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("early reader Close retained the connection mutex")
	}
}
