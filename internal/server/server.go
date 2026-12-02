// Package server implements `unison -server`: a thin stateless
// filesystem-access endpoint speaking the newline-delimited JSON
// protocol defined in internal/replica/wire.go over stdin/stdout.
// The remote side never reconciles or keeps live archives — the initiator
// keeps state. Diagnostic exports write client-supplied snapshots only.
//
// stdout carries ONLY protocol frames; all diagnostics go to stderr.
package server

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
)

const version = replica.ProtocolVersion

// Run serves one remote session: read requests from r, write responses
// to w, diagnostics to errw. Returns the process exit code.
func Run(r io.Reader, w io.Writer, errw io.Writer) int {
	dec := json.NewDecoder(r)
	enc := json.NewEncoder(w)
	local := &replica.Local{}
	s := &srv{dec: dec, enc: enc, errw: errw, local: local}
	for {
		var req replica.WireRequest
		err := dec.Decode(&req)
		if err == io.EOF {
			return 0
		}
		if err != nil {
			fmt.Fprintf(errw, "server: bad request: %v\n", err)
			return 2
		}
		if req.Op == "quit" {
			return 0
		}
		s.handle(&req)
	}
}

// srv holds the per-connection serving state.
type srv struct {
	dec   *json.Decoder
	enc   *json.Encoder
	errw  io.Writer
	local *replica.Local
}

func (s *srv) replyOK(id int, res *replica.WireResult) {
	s.write(&replica.WireResponse{ID: id, OK: true, Result: orEmpty(res)})
}

func (s *srv) replyErr(id int, err error) {
	s.write(&replica.WireResponse{ID: id, OK: false, Err: err.Error(), Code: replica.WireErrCode(err)})
}

func (s *srv) write(r *replica.WireResponse) {
	if err := s.enc.Encode(r); err != nil {
		fmt.Fprintf(s.errw, "server: write response: %v\n", err)
	}
}

func orEmpty(r *replica.WireResult) replica.WireResult {
	if r == nil {
		return replica.WireResult{}
	}
	return *r
}

func (s *srv) handle(req *replica.WireRequest) {
	switch req.Op {
	case "backup":
		if req.Backup == nil {
			s.replyErr(req.ID, errors.New("missing backup settings"))
			return
		}
		if err := s.local.Backup(req.Root, req.Path, req.Src, *req.Backup); err != nil {
			s.replyErr(req.ID, err)
			return
		}
		s.replyOK(req.ID, nil)
	case "backupDirectory":
		if req.Backup == nil {
			s.replyErr(req.ID, errors.New("missing backup settings"))
			return
		}
		dir, err := s.local.CentralBackupDirectory(*req.Backup)
		if err != nil {
			s.replyErr(req.ID, err)
			return
		}
		s.replyOK(req.ID, &replica.WireResult{Directory: dir})
	case "ping":
		if req.Version != version {
			s.replyErr(req.ID, fmt.Errorf("incompatible client protocol %q; expected %q", req.Version, version))
			return
		}
		root, err := replica.CanonicalRootPath(req.Root)
		if err != nil {
			s.replyErr(req.ID, err)
			return
		}
		s.replyOK(req.ID, &replica.WireResult{Version: version, ArchiveRoot: replica.ArchiveRootName(core.CanonicalHostName(), root), RootPath: root})

	case "scan":
		opts, err := replica.ScanOptsFromWire(req.Opts)
		if err != nil {
			s.replyErr(req.ID, err)
			return
		}
		infos, errs, err := scan.Tree(req.Root, req.Subpaths, opts)
		if err != nil {
			s.replyErr(req.ID, err)
			return
		}
		em := map[string]string{}
		for p, e := range errs {
			em[p] = e.Error()
		}
		s.replyOK(req.ID, &replica.WireResult{Infos: replica.InfosToWire(infos), Errs: em})

	case "lstat":
		inf, err := s.local.Lstat(req.Path)
		if err != nil {
			if os.IsNotExist(err) {
				s.replyOK(req.ID, &replica.WireResult{Exists: false})
				return
			}
			s.replyErr(req.ID, err)
			return
		}
		s.replyOK(req.ID, &replica.WireResult{Exists: true, Info: replica.InfoToWire(inf)})

	case "fingerprint":
		fp, err := s.local.Fingerprint(req.Path)
		if err != nil {
			s.replyErr(req.ID, err)
			return
		}
		s.replyOK(req.ID, &replica.WireResult{Fp: hex.EncodeToString(fp[:])})
	case "fingerprintPrefix":
		fp, err := s.local.FingerprintPrefix(req.Path, req.Offset)
		if err != nil {
			s.replyErr(req.ID, err)
			return
		}
		s.replyOK(req.ID, &replica.WireResult{Fp: hex.EncodeToString(fp[:])})

	case "readFile":
		s.serveReadFile(req)

	case "writeTemp":
		s.serveWriteTemp(req)
	case "writeTestFile":
		if req.Resume || req.Offset != 0 || !filepath.IsAbs(req.Dst) {
			s.drainWriteTemp(req)
			s.replyErr(req.ID, errors.New("test fixture writes require an absolute path without resume"))
			return
		}
		s.serveWriteTemp(req)
	case "dumpArchive":
		dir := core.StateDir()
		path, err := replica.ArchiveDumpPath(dir, req.Dst)
		if err == nil && (req.Resume || req.Offset != 0) {
			err = errors.New("archive dumps cannot resume partial writes")
		}
		if err == nil {
			err = os.MkdirAll(dir, 0o700)
		}
		if err == nil {
			err = replica.CheckArchiveDumpDestination(path)
		}
		if err != nil {
			s.drainWriteTemp(req)
			s.replyErr(req.ID, err)
			return
		}
		req.Dst = path
		s.serveWriteTemp(req)

	case "rename":
		if err := os.Rename(req.Src, req.Dst); err != nil {
			s.replyErr(req.ID, err)
			return
		}
		s.replyOK(req.ID, nil)

	case "removeTmp":
		err := os.Remove(req.Path)
		if err != nil && !os.IsNotExist(err) {
			s.replyErr(req.ID, err)
			return
		}
		s.replyOK(req.ID, nil)

	case "mkdir":
		inf, err := s.local.Mkdir(req.Path, os.FileMode(req.Mode))
		if err != nil {
			s.replyErr(req.ID, err)
			return
		}
		s.replyOK(req.ID, &replica.WireResult{Info: replica.InfoToWire(inf)})

	case "symlink":
		if err := os.Symlink(req.Target, req.Path); err != nil {
			s.replyErr(req.ID, err)
			return
		}
		s.replyOK(req.ID, nil)

	case "removeAll":
		if err := s.local.RemoveAll(req.Path); err != nil {
			s.replyErr(req.ID, err)
			return
		}
		s.replyOK(req.ID, nil)

	case "setprops":
		options, err := replica.PropOptsFromWire(req.POpts)
		if err != nil {
			s.replyErr(req.ID, err)
			return
		}
		inf, err := s.local.SetProps(req.Path, *replica.PropsFromWire(req.Props), options)
		if err != nil {
			s.replyErr(req.ID, err)
			return
		}
		s.replyOK(req.ID, &replica.WireResult{Info: replica.InfoToWire(inf)})
	case "xattrs":
		attrs, err := s.local.ReadXattrs(req.Path, req.XattrOpts)
		if err != nil {
			s.replyErr(req.ID, err)
			return
		}
		s.replyOK(req.ID, &replica.WireResult{Xattrs: attrs})

	case "tempCleanup":
		tempCleanup(req.Root, req.Scope)
		s.replyOK(req.ID, nil)

	default:
		s.replyErr(req.ID, fmt.Errorf("unknown op %q", req.Op))
	}
}

// serveReadFile streams a file as {data,more} frames of <=256KiB.
func (s *srv) serveReadFile(req *replica.WireRequest) {
	f, err := s.local.ReadFileAt(req.Path, req.Offset)
	if err != nil {
		s.replyErr(req.ID, err)
		return
	}
	defer f.Close()
	buf := make([]byte, 256*1024)
	for {
		n, rerr := f.Read(buf)
		if n > 0 {
			s.replyOK(req.ID, &replica.WireResult{
				Data: base64.StdEncoding.EncodeToString(buf[:n]),
				More: rerr == nil,
			})
			if rerr != nil {
				return
			}
			continue
		}
		switch {
		case rerr == io.EOF:
			s.replyOK(req.ID, &replica.WireResult{More: false})
		case rerr != nil:
			s.replyErr(req.ID, rerr)
		default:
			continue // n==0, err==nil: retry
		}
		return
	}
}

// serveWriteTemp consumes one stream into a temp, dump, or in-place test file.
func (s *srv) serveWriteTemp(first *replica.WireRequest) {
	direct := first.Op == "writeTestFile"
	tmp := replica.TempName(first.Scope, first.Dst)
	var f *os.File
	var err error
	switch {
	case direct:
		f, err = os.OpenFile(first.Dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	case first.Resume:
		local := &replica.Local{RootPath: first.Scope}
		f, tmp, err = local.OpenPartial(first.Dst, first.Offset)
	default:
		mode := os.FileMode(0o666)
		if first.Op == "dumpArchive" {
			mode = 0o600
		}
		f, err = os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	}
	if err != nil {
		// Drain remaining frames best-effort, then report.
		s.drainWriteTemp(first)
		s.replyErr(first.ID, err)
		return
	}
	req := first
	fail := func(err error) {
		f.Close()
		if !first.Resume && !direct {
			os.Remove(tmp)
		}
		if first.Op == "dumpArchive" || direct {
			s.drainWriteTemp(req)
		}
		s.replyErr(first.ID, err)
	}
	for {
		if req.Abort {
			fail(errors.New("transfer aborted by client"))
			return
		}
		if req.Data != "" {
			b, err := base64.StdEncoding.DecodeString(req.Data)
			if err != nil {
				fail(err)
				return
			}
			if (first.Op == "dumpArchive" || direct) && len(b) > 256*1024 {
				fail(errors.New("stream frame exceeds 256 KiB"))
				return
			}
			if _, err := f.Write(b); err != nil {
				fail(err)
				return
			}
		}
		if !req.More {
			break
		}
		var nxt replica.WireRequest
		if err := s.dec.Decode(&nxt); err != nil {
			fail(fmt.Errorf("reading chunk frame: %w", err))
			return
		}
		if nxt.ID != first.ID || nxt.Op != first.Op {
			fail(fmt.Errorf("expected %s frame id=%d, got op=%q id=%d", first.Op, first.ID, nxt.Op, nxt.ID))
			return
		}
		req = &nxt
	}
	if err := f.Sync(); err != nil {
		fail(err)
		return
	}
	if err := f.Close(); err != nil {
		if !first.Resume && !direct {
			os.Remove(tmp)
		}
		s.replyErr(first.ID, err)
		return
	}
	if first.Op == "dumpArchive" {
		if err := os.Rename(tmp, first.Dst); err != nil {
			os.Remove(tmp)
			s.replyErr(first.ID, err)
			return
		}
		s.replyOK(first.ID, nil)
		return
	}
	if direct {
		s.replyOK(first.ID, nil)
		return
	}
	s.replyOK(first.ID, &replica.WireResult{Tmp: tmp})
}

// drainWriteTemp consumes the rest of a failed write's frames so the
// next request parses cleanly (best effort — the connection usually
// dies on transport errors anyway).
func (s *srv) drainWriteTemp(first *replica.WireRequest) {
	for first.More {
		var nxt replica.WireRequest
		if err := s.dec.Decode(&nxt); err != nil {
			return
		}
		first = &nxt
	}
}

// tempCleanup removes stale temps carrying this replica's infix under
// root (os.ml:125-155 via update.ml:245-251 — foreign temps survive).
func tempCleanup(root, scope string) {
	infix := replica.TempInfix(scope)
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil //nolint:nilerr // best-effort cleanup: skip unreadable entries
		}
		n := info.Name()
		if !info.IsDir() && strings.HasPrefix(n, ".unison.") &&
			strings.Contains(n, infix) && strings.HasSuffix(n, "unison.tmp") &&
			time.Since(info.ModTime()) > 30*24*time.Hour {
			os.Remove(p)
		}
		return nil
	})
}
