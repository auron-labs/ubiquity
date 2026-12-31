// Package server implements `unison -server`: a thin filesystem-access
// endpoint speaking the gob protocol defined in internal/replica/wire.go
// over stdin/stdout, serving each op with the matching replica.Local method.
// The remote side never reconciles or keeps live archives — the initiator
// keeps state. Diagnostic exports write client-supplied snapshots only.
//
// stdout carries ONLY protocol frames; all diagnostics go to stderr.
package server

import (
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
)

// Run serves one remote session: read requests from r, write responses
// to w, diagnostics to errw. Returns the process exit code.
func Run(r io.Reader, w io.Writer, errw io.Writer) int {
	s := &srv{dec: gob.NewDecoder(r), enc: gob.NewEncoder(w), errw: errw, local: &replica.Local{}}
	for {
		var req replica.WireRequest
		err := s.dec.Decode(&req)
		if errors.Is(err, io.EOF) {
			return 0
		}
		if err != nil {
			fmt.Fprintf(errw, "server: bad request: %v\n", err)
			return 2
		}
		if req.Op == replica.OpQuit {
			return 0
		}
		s.handle(&req)
	}
}

type srv struct {
	dec   *gob.Decoder
	enc   *gob.Encoder
	errw  io.Writer
	local *replica.Local
}

func (s *srv) reply(id int, res replica.WireResult, err error) {
	r := &replica.WireResponse{ID: id, OK: true, Result: res}
	if err != nil {
		r = &replica.WireResponse{ID: id, Err: err.Error(), Code: replica.WireErrCode(err)}
	}
	if err := s.enc.Encode(r); err != nil {
		fmt.Fprintf(s.errw, "server: write response: %v\n", err)
	}
}

func (s *srv) handle(req *replica.WireRequest) {
	var res replica.WireResult
	var err error
	switch req.Op {
	case replica.OpPing:
		if req.Version != replica.ProtocolVersion {
			err = fmt.Errorf("incompatible client protocol %q; expected %q", req.Version, replica.ProtocolVersion)
			break
		}
		var root string
		if root, err = replica.CanonicalRootPath(req.Root); err == nil {
			s.local = &replica.Local{RootPath: root, Canon: req.Scope}
			res = replica.WireResult{Version: replica.ProtocolVersion, ArchiveRoot: replica.ArchiveRootName(core.CanonicalHostName(), root), RootPath: root, BootID: s.local.BootID()}
		}
	case replica.OpBackup:
		err = s.local.Backup(req.Name, req.Path, req.Backup)
	case replica.OpBackupDirectory:
		res.Directory, err = s.local.CentralBackupDirectory(req.Backup)
	case replica.OpTree, replica.OpTreeAt:
		var opts *scan.Options
		if opts, err = replica.ScanOptsFromWire(req.Scan); err != nil {
			break
		}
		var errs map[string]error
		if req.Op == replica.OpTree {
			res.Infos, errs, err = s.local.Tree(req.Subpaths, opts)
		} else {
			res.Infos, errs, err = s.local.TreeAt(req.Path, opts)
		}
		res.Errs = make(map[string]string, len(errs))
		for p, e := range errs {
			res.Errs[p] = e.Error()
		}
	case replica.OpLstat:
		res.Info, err = s.local.Lstat(req.Path)
	case replica.OpMkdir:
		res.Info, err = s.local.Mkdir(req.Path, os.FileMode(req.Mode))
	case replica.OpSetProps:
		var options *replica.PropOpts
		if options, err = replica.PropOptsFromWire(req.PropOpts); err == nil {
			res.Info, err = s.local.SetProps(req.Path, req.Props, options)
		}
	case replica.OpFingerprint:
		res.Fp, err = s.local.Fingerprint(req.Path)
	case replica.OpFingerprintPrefix:
		res.Fp, err = s.local.FingerprintPrefix(req.Path, req.Offset)
	case replica.OpReadXattrs:
		res.Xattrs, err = s.local.ReadXattrs(req.Path, req.Xattrs)
	case replica.OpReadFile:
		s.serveReadFile(req)
		return
	case replica.OpWriteTemp:
		in := s.frames(req.ID)
		res.Tmp, err = s.local.WriteTemp(req.Path, in)
		err = in.finish(err)
	case replica.OpWritePartial:
		in := s.frames(req.ID)
		err = in.finish(s.local.WritePartial(req.Path, req.Offset, in))
	case replica.OpWriteTestFile:
		in := s.frames(req.ID)
		err = errors.New("test fixture writes require an absolute path")
		if filepath.IsAbs(req.Path) {
			err = s.local.WriteTestFile(req.Path, in)
		}
		err = in.finish(err)
	case replica.OpDumpArchive:
		in := s.frames(req.ID)
		err = in.finish(s.local.DumpArchive(core.StateDir(), req.Name, in))
	case replica.OpRename:
		err = s.local.Rename(req.Path, req.Dst)
	case replica.OpRemoveTmp:
		err = s.local.RemoveTmp(req.Path)
	case replica.OpSymlink:
		err = s.local.Symlink(req.Path, req.Target)
	case replica.OpRemoveAll:
		err = s.local.RemoveAll(req.Path)
	case replica.OpTempCleanup:
		s.local.TempCleanup()
	case replica.OpFlush:
		err = s.local.Flush(req.Subpaths)
	default:
		err = fmt.Errorf("unknown op %q", req.Op)
	}
	s.reply(req.ID, res, err)
}

// serveReadFile streams a file as data frames of at most WireChunk bytes.
func (s *srv) serveReadFile(req *replica.WireRequest) {
	f, err := s.local.ReadFileAt(req.Path, req.Offset)
	if err != nil {
		s.reply(req.ID, replica.WireResult{}, err)
		return
	}
	defer f.Close()
	buf := make([]byte, replica.WireChunk)
	for {
		n, err := io.ReadFull(f, buf)
		switch err {
		case nil:
			s.reply(req.ID, replica.WireResult{Data: buf[:n], More: true}, nil)
			continue
		case io.EOF, io.ErrUnexpectedEOF:
			s.reply(req.ID, replica.WireResult{Data: buf[:n]}, nil)
		default:
			s.reply(req.ID, replica.WireResult{}, err)
		}
		return
	}
}

// frameReader reads the data frames of one client stream (the mirror of
// replica's sshReader).
type frameReader struct {
	s    *srv
	id   int
	buf  []byte
	more bool  // frames of this stream remain on the connection
	err  error // terminal error; io.EOF after the final frame
}

func (s *srv) frames(id int) *frameReader { return &frameReader{s: s, id: id, more: true} }

func (r *frameReader) Read(p []byte) (int, error) {
	for len(r.buf) == 0 && r.err == nil {
		r.next()
	}
	if len(r.buf) > 0 {
		n := copy(p, r.buf)
		r.buf = r.buf[n:]
		return n, nil
	}
	return 0, r.err
}

func (r *frameReader) next() {
	var f replica.WireRequest
	if err := r.s.dec.Decode(&f); err != nil {
		r.more, r.err = false, fmt.Errorf("reading data frame: %w", err)
		return
	}
	r.more = f.More
	switch {
	case f.ID != r.id || f.Op != "":
		r.err = fmt.Errorf("expected data frame for request %d, got op=%q id=%d", r.id, f.Op, f.ID)
	case f.Abort:
		r.more, r.err = false, errors.New("transfer aborted by client")
	case len(f.Data) > replica.WireChunk:
		r.err = fmt.Errorf("data frame exceeds %d bytes", replica.WireChunk)
	case !f.More:
		r.buf, r.err = f.Data, io.EOF
	default:
		r.buf = f.Data
	}
}

// finish consumes the frames the op left unread, so the next request
// parses, and passes the op's error through.
func (r *frameReader) finish(err error) error {
	for r.more {
		r.next()
	}
	return err
}
