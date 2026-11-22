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

func TestArchiveDumpStreamsAndAborts(t *testing.T) {
	for _, abort := range []bool{false, true} {
		t.Run(map[bool]string{false: "complete", true: "abort"}[abort], func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("UNISON", dir)
			name := "ar" + strings.Repeat("b", 32) + ".unison.dump"
			path := filepath.Join(dir, name)
			if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
				t.Fatal(err)
			}
			var input, output, diagnostics bytes.Buffer
			encoder := json.NewEncoder(&input)
			for _, request := range []replica.WireRequest{
				{ID: 1, Op: "dumpArchive", Dst: name, Data: base64.StdEncoding.EncodeToString([]byte("first")), More: true},
				{ID: 1, Op: "dumpArchive", Dst: name, Data: base64.StdEncoding.EncodeToString([]byte("second")), Abort: abort},
				{ID: 2, Op: "ping", Version: replica.ProtocolVersion},
			} {
				if err := encoder.Encode(request); err != nil {
					t.Fatal(err)
				}
			}
			if code := Run(&input, &output, &diagnostics); code != 0 || diagnostics.Len() != 0 {
				t.Fatalf("server exit %d: %s", code, &diagnostics)
			}
			decoder := json.NewDecoder(&output)
			var dump, ping replica.WireResponse
			if err := decoder.Decode(&dump); err != nil {
				t.Fatal(err)
			}
			if err := decoder.Decode(&ping); err != nil {
				t.Fatal(err)
			}
			if dump.OK == abort || !ping.OK {
				t.Fatalf("bad stream completion: %+v %+v", dump, ping)
			}
			want := "firstsecond"
			if abort {
				want = "old"
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != want {
				t.Fatalf("dump completion = %q, want %q: %v", data, want, err)
			}
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm() != 0o600 {
				t.Fatalf("dump permission: %v %v", info, err)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 {
				t.Fatalf("temporary metadata survived: %v %v", entries, err)
			}
		})
	}
}

func TestArchiveDumpRejectsMalformedFramesAndDrains(t *testing.T) {
	for _, data := range []string{"not base64!", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("x"), 256*1024+1))} {
		dir := t.TempDir()
		t.Setenv("UNISON", dir)
		name := "ar" + strings.Repeat("d", 32) + ".unison.dump"
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("old complete metadata"), 0o600); err != nil {
			t.Fatal(err)
		}
		var input, output, diagnostics bytes.Buffer
		encoder := json.NewEncoder(&input)
		for _, request := range []replica.WireRequest{
			{ID: 1, Op: "dumpArchive", Dst: name, Data: data, More: true},
			{ID: 1, Op: "dumpArchive", Dst: name, Data: "dGFpbA=="},
			{ID: 2, Op: "ping", Version: replica.ProtocolVersion},
		} {
			if err := encoder.Encode(request); err != nil {
				t.Fatal(err)
			}
		}
		if code := Run(&input, &output, &diagnostics); code != 0 || diagnostics.Len() != 0 {
			t.Fatalf("server exit %d: %s", code, &diagnostics)
		}
		decoder := json.NewDecoder(&output)
		var dump, ping replica.WireResponse
		if err := decoder.Decode(&dump); err != nil {
			t.Fatal(err)
		}
		if err := decoder.Decode(&ping); err != nil {
			t.Fatal(err)
		}
		if dump.OK || !ping.OK {
			t.Fatalf("malformed frame was accepted or corrupted the next request: %+v %+v", dump, ping)
		}
		body, err := os.ReadFile(path)
		if err != nil || string(body) != "old complete metadata" {
			t.Fatalf("malformed stream replaced old dump: %q %v", body, err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 1 {
			t.Fatalf("malformed stream left metadata temps: %v %v", entries, err)
		}
	}
}
