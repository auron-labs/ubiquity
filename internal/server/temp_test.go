package server

import (
	"bytes"
	"encoding/json"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServerWriteTempsAreExclusive(t *testing.T) {
	root := t.TempDir()
	dst := filepath.Join(root, "f")
	var input, output bytes.Buffer
	enc := json.NewEncoder(&input)
	for id, data := range []string{"b25l", "dHdv"} {
		enc.Encode(replica.WireRequest{ID: id + 1, Op: "writeTemp", Dst: dst, Scope: root, Data: data})
	}
	if code := Run(&input, &output, &output); code != 0 {
		t.Fatalf("server exit %d: %s", code, &output)
	}
	dec := json.NewDecoder(strings.NewReader(output.String()))
	var first, second replica.WireResponse
	if err := dec.Decode(&first); err != nil {
		t.Fatal(err)
	}
	if err := dec.Decode(&second); err != nil {
		t.Fatal(err)
	}
	if !first.OK || !second.OK || first.Result.Tmp == second.Result.Tmp {
		t.Fatalf("temps collide: %+v %+v", first, second)
	}
	for path, want := range map[string]string{first.Result.Tmp: "one", second.Result.Tmp: "two"} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("%s: %q %v", path, got, err)
		}
	}
}
