package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/replica"
)

func TestFixtureWritePreservesIdentityAndDrainsBadFrames(t *testing.T) {
	for _, data := range []string{"!bad-base64", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", 256*1024+1)))} {
		dir := t.TempDir()
		path := filepath.Join(dir, "file")
		if err := os.WriteFile(path, []byte("old"), 0o640); err != nil {
			t.Fatal(err)
		}
		before, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		var input, output, diagnostics bytes.Buffer
		enc := json.NewEncoder(&input)
		for _, req := range []replica.WireRequest{
			{ID: 1, Op: "writeTestFile", Dst: path, Data: data, More: true},
			{ID: 1, Op: "writeTestFile", Dst: path},
			{ID: 2, Op: "writeTestFile", Dst: path, Data: base64.StdEncoding.EncodeToString([]byte("replacement"))},
			{ID: 3, Op: "ping", Version: replica.ProtocolVersion, Root: dir},
		} {
			if err := enc.Encode(req); err != nil {
				t.Fatal(err)
			}
		}
		if code := Run(&input, &output, &diagnostics); code != 0 {
			t.Fatal(code, diagnostics.String())
		}
		dec := json.NewDecoder(&output)
		for id := 1; id <= 3; id++ {
			var reply replica.WireResponse
			if err := dec.Decode(&reply); err != nil {
				t.Fatal(err)
			}
			if reply.ID != id || reply.OK != (id != 1) {
				t.Fatalf("bad stream recovery: %+v", reply)
			}
		}
		after, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !os.SameFile(before, after) || after.Mode().Perm() != before.Mode().Perm() || string(contents) != "replacement" {
			t.Fatal("fixture stream replaced the inode, permissions or contents")
		}
	}
}
