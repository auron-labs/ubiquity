package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/replica"
)

func TestServerProtocolVersion(t *testing.T) {
	for _, version := range []string{"", "unison-rs/0.1.0", "unison-rs/0.4.0", "unison-rs/0.5.0", "unison-rs/0.6.0", "unison-rs/0.7.0", "unison-rs/0.8.0", "unison-rs/0.9.0", "unison-rs/0.11.0", "unison-rs/0.12.0", replica.ProtocolVersion} {
		var input, output, diagnostics bytes.Buffer
		if err := json.NewEncoder(&input).Encode(replica.WireRequest{ID: 1, Op: "ping", Version: version}); err != nil {
			t.Fatal(err)
		}
		if code := Run(&input, &output, &diagnostics); code != 0 {
			t.Fatalf("server exit %d: %s", code, &diagnostics)
		}
		var reply replica.WireResponse
		if err := json.NewDecoder(&output).Decode(&reply); err != nil {
			t.Fatal(err)
		}
		if reply.OK != (version == replica.ProtocolVersion) {
			t.Fatalf("version %q: %+v", version, reply)
		}
		if reply.OK && reply.Result.Version != version {
			t.Fatalf("version reply: %+v", reply)
		}
	}
}

func TestServerWriteTempsAreExclusive(t *testing.T) {
	root := t.TempDir()
	dst := filepath.Join(root, "f")
	var input, output bytes.Buffer
	enc := json.NewEncoder(&input)
	for id, data := range []string{"b25l", "dHdv"} {
		if err := enc.Encode(replica.WireRequest{ID: id + 1, Op: "writeTemp", Dst: dst, Scope: root, Data: data}); err != nil {
			t.Fatal(err)
		}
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

func TestServerRetainsAndResumesAbortedPartial(t *testing.T) {
	root := t.TempDir()
	dst := filepath.Join(root, "f")
	var input, output, diagnostics bytes.Buffer
	enc := json.NewEncoder(&input)
	for _, req := range []replica.WireRequest{
		{ID: 1, Op: "writeTemp", Dst: dst, Scope: root, Resume: true, Data: base64.StdEncoding.EncodeToString([]byte("prefix")), More: true},
		{ID: 1, Op: "writeTemp", Dst: dst, Scope: root, Resume: true, Abort: true},
		{ID: 2, Op: "writeTemp", Dst: dst, Scope: root, Resume: true, Offset: 6, Data: base64.StdEncoding.EncodeToString([]byte("suffix"))},
		{ID: 3, Op: "fingerprintPrefix", Path: replica.PartialName(root, dst), Offset: 6},
	} {
		if err := enc.Encode(req); err != nil {
			t.Fatal(err)
		}
	}
	if code := Run(&input, &output, &diagnostics); code != 0 || diagnostics.Len() != 0 {
		t.Fatalf("server exit %d: %s", code, &diagnostics)
	}
	dec := json.NewDecoder(&output)
	var aborted, resumed, fingerprint replica.WireResponse
	for _, reply := range []*replica.WireResponse{&aborted, &resumed, &fingerprint} {
		if err := dec.Decode(reply); err != nil {
			t.Fatal(err)
		}
	}
	if aborted.OK || !resumed.OK || !fingerprint.OK || fingerprint.Result.Fp != fmt.Sprintf("%x", sha256.Sum256([]byte("prefix"))) {
		t.Fatalf("resume replies: %+v %+v %+v", aborted, resumed, fingerprint)
	}
	if got, err := os.ReadFile(resumed.Result.Tmp); err != nil || string(got) != "prefixsuffix" {
		t.Fatalf("retained partial: %q %v", got, err)
	}
}
