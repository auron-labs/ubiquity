package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/replica"
)

// serve runs the server over reqs and decodes every reply.
func serve(t *testing.T, reqs ...replica.WireRequest) []replica.WireResponse {
	t.Helper()
	var input, output, diagnostics bytes.Buffer
	enc := gob.NewEncoder(&input)
	for _, req := range reqs {
		if err := enc.Encode(req); err != nil {
			t.Fatal(err)
		}
	}
	if code := Run(&input, &output, &diagnostics); code != 0 || diagnostics.Len() != 0 {
		t.Fatalf("server exit %d: %s", code, &diagnostics)
	}
	var replies []replica.WireResponse
	dec := gob.NewDecoder(&output)
	for {
		var reply replica.WireResponse
		err := dec.Decode(&reply)
		if errors.Is(err, io.EOF) {
			return replies
		}
		if err != nil {
			t.Fatal(err)
		}
		replies = append(replies, reply)
	}
}

func ping(id int, root string) replica.WireRequest {
	return replica.WireRequest{ID: id, Op: replica.OpPing, Version: replica.ProtocolVersion, Root: root, Scope: root}
}

// stream frames header's data the way the client does.
func stream(header replica.WireRequest, chunks ...string) []replica.WireRequest {
	reqs := []replica.WireRequest{header}
	for _, chunk := range chunks {
		reqs = append(reqs, replica.WireRequest{ID: header.ID, Data: []byte(chunk), More: true})
	}
	return append(reqs, replica.WireRequest{ID: header.ID})
}

func TestServerProtocolVersion(t *testing.T) {
	for _, version := range []string{"unison-rs/0.13.0", replica.ProtocolVersion} {
		reply := serve(t, replica.WireRequest{ID: 1, Op: replica.OpPing, Version: version, Root: t.TempDir()})[0]
		if reply.OK != (version == replica.ProtocolVersion) || reply.OK && reply.Result.Version != version {
			t.Fatalf("version %q: %+v", version, reply)
		}
	}
}

func TestServerWriteTempsAreExclusive(t *testing.T) {
	root := t.TempDir()
	dst := filepath.Join(root, "f")
	reqs := []replica.WireRequest{ping(1, root)}
	reqs = append(reqs, stream(replica.WireRequest{ID: 2, Op: replica.OpWriteTemp, Path: dst}, "one")...)
	reqs = append(reqs, stream(replica.WireRequest{ID: 3, Op: replica.OpWriteTemp, Path: dst}, "two")...)
	replies := serve(t, reqs...)
	first, second := replies[1], replies[2]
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
	partial := replica.PartialName(&replica.Local{RootPath: root}, dst)
	replies := serve(t,
		ping(1, root),
		replica.WireRequest{ID: 2, Op: replica.OpWritePartial, Path: dst},
		replica.WireRequest{ID: 2, Data: []byte("prefix"), More: true},
		replica.WireRequest{ID: 2, Abort: true},
		replica.WireRequest{ID: 3, Op: replica.OpFingerprintPrefix, Path: partial, Offset: 6},
	)
	aborted, fingerprint := replies[1], replies[2]
	if aborted.OK || !fingerprint.OK || fingerprint.Result.Fp != sha256.Sum256([]byte("prefix")) {
		t.Fatalf("abort replies: %+v %+v", aborted, fingerprint)
	}
	resumed := serve(t, append([]replica.WireRequest{ping(1, root)}, stream(replica.WireRequest{ID: 2, Op: replica.OpWritePartial, Path: dst, Offset: 6}, "suffix")...)...)[1]
	if got, err := os.ReadFile(partial); !resumed.OK || err != nil || string(got) != "prefixsuffix" {
		t.Fatalf("retained partial: %+v %q %v", resumed, got, err)
	}
}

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
			replies := serve(t,
				replica.WireRequest{ID: 1, Op: replica.OpDumpArchive, Name: name},
				replica.WireRequest{ID: 1, Data: []byte("first"), More: true},
				replica.WireRequest{ID: 1, Data: []byte("second"), More: true},
				replica.WireRequest{ID: 1, Abort: abort},
				ping(2, dir),
			)
			if replies[0].OK == abort || !replies[1].OK {
				t.Fatalf("bad stream completion: %+v", replies)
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

// A rejected stream must leave its target untouched and consume its frames,
// so the next request still parses.
func TestStreamRejectsBadFramesAndDrains(t *testing.T) {
	name := "ar" + strings.Repeat("d", 32) + ".unison.dump"
	for _, op := range []string{replica.OpWriteTemp, replica.OpWriteTestFile, replica.OpDumpArchive} {
		for frame, bad := range map[string]replica.WireRequest{
			"oversized": {ID: 1, Data: bytes.Repeat([]byte("x"), replica.WireChunk+1), More: true},
			"foreign":   {ID: 7, Data: []byte("x"), More: true},
		} {
			t.Run(op+"/"+frame, func(t *testing.T) {
				dir := t.TempDir()
				t.Setenv("UNISON", dir)
				path := filepath.Join(dir, name)
				if err := os.WriteFile(path, []byte("old"), 0o640); err != nil {
					t.Fatal(err)
				}
				header := replica.WireRequest{ID: 1, Op: op, Path: path, Name: name}
				replies := serve(t, header, bad, replica.WireRequest{ID: 1, Data: []byte("tail"), More: true}, replica.WireRequest{ID: 1}, ping(2, dir))
				if len(replies) != 2 || replies[0].OK || !replies[1].OK {
					t.Fatalf("bad frame accepted or corrupted the next request: %+v", replies)
				}
				// Fixture writes edit in place and may keep partial data.
				if data, err := os.ReadFile(path); op != replica.OpWriteTestFile && (err != nil || string(data) != "old") {
					t.Fatalf("rejected stream wrote its target: %q %v", data, err)
				}
				if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
					t.Fatalf("rejected stream left temps: %v %v", entries, err)
				}
			})
		}
	}
}

func TestFixtureWritePreservesIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("old"), 0o640); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if reply := serve(t, stream(replica.WireRequest{ID: 1, Op: replica.OpWriteTestFile, Path: path}, "replacement")...)[0]; !reply.OK {
		t.Fatal(reply.Err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(path)
	if err != nil || !os.SameFile(before, after) || after.Mode().Perm() != before.Mode().Perm() || string(contents) != "replacement" {
		t.Fatal("fixture stream replaced the inode, permissions or contents", err)
	}
}

// Corrupt or truncated input must end the session with an error, never a panic.
func TestServerRejectsGarbledStreams(t *testing.T) {
	var valid bytes.Buffer
	if err := gob.NewEncoder(&valid).Encode(ping(1, t.TempDir())); err != nil {
		t.Fatal(err)
	}
	for i := range valid.Len() {
		flipped := bytes.Clone(valid.Bytes())
		flipped[i] ^= 0xff
		for _, input := range [][]byte{valid.Bytes()[:i], flipped} {
			var output, diagnostics bytes.Buffer
			if code := Run(bytes.NewReader(input), &output, &diagnostics); code != 0 && code != 2 {
				t.Fatalf("exit %d for %x", code, input)
			}
		}
	}
}
