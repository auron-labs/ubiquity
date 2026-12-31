package replica

import (
	"bufio"
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/shell"
	"github.com/aaronflorey/unison-rs/internal/trace"
	"github.com/aaronflorey/unison-rs/internal/version"
	"github.com/aaronflorey/unison-rs/internal/xattr"
)

// SSH is a Target over a `unison -server` subprocess reached through
// the system ssh executable. Requests are serialized over stdin;
// responses read from stdout. The server must never write anything but
// protocol frames to stdout.
type SSH struct {
	root        Root // as dialled; Path is the server's canonical root path
	archiveRoot string
	bootID      string
	cmd         *exec.Cmd
	enc         *gob.Encoder
	dec         *gob.Decoder
	stdin       io.WriteCloser
	stderr      *capBuf
	mu          sync.Mutex
	nextID      int
	closed      bool
}

func (s *SSH) Backup(path, abs string, o BackupOptions) error {
	_, err := s.rpc(&WireRequest{Op: OpBackup, Name: path, Path: abs, Backup: o})
	return err
}

// capBuf keeps the last N bytes of remote stderr for diagnostics.
type capBuf struct {
	mu  sync.Mutex
	buf []byte
	max int
}

func (c *capBuf) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.buf = append(c.buf, p...)
	if len(c.buf) > c.max {
		c.buf = c.buf[len(c.buf)-c.max:]
	}
	return len(p), nil
}
func (c *capBuf) String() string { c.mu.Lock(); defer c.mu.Unlock(); return string(c.buf) }

// dialSSH spawns `ssh -e none [-l user] [-p port] <sshargs...> host
// <exe> -server` and validates the server with a ping round-trip
// (buildShellConnection analogue, remote.ml).
func dialSSH(ctx context.Context, r Root, o SSHOptions) (*SSH, error) {
	sshcmd := o.SSHCmd
	if sshcmd == "" {
		sshcmd = "ssh"
	}
	exe := o.ServerCmd
	if exe == "" {
		// remote.ml buildShellConnection: the program's own bare name, which
		// the login shell on the host finds on its PATH.
		exe = filepath.Base(os.Args[0])
	}
	if o.AddVersionNo {
		exe += "-" + version.Major
	}
	// The executable suffix identifies the application release; ping still
	// validates the independently versioned wire protocol.
	command := exe + " -server"
	remoteArgs := []string{shell.Quote(exe) + " -server"}
	if o.ServerCmd != "" {
		// Source splits configured command text before handing it to SSH.
		remoteArgs = shell.SplitWords(command)
	}

	var argv []string
	if r.User != "" {
		argv = append(argv, "-l", r.User)
	}
	if r.Port != "" {
		argv = append(argv, "-p", r.Port)
	}
	argv = append(argv, r.Host, "-e", "none")
	argv = append(argv, shell.SplitWords(o.SSHArgs)...)
	argv = append(argv, remoteArgs...)

	trace.FromContext(ctx).Debugf("remote", "Shell connection: %s (%s)\n", sshcmd, strings.Join(argv, ", "))
	cmd := exec.CommandContext(ctx, sshcmd, argv...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr := &capBuf{max: 64 * 1024}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("ssh %s: %w", r.Canon, err)
	}
	out := bufio.NewReader(stdout)
	s := &SSH{
		root: r, cmd: cmd,
		enc: gob.NewEncoder(stdin), dec: gob.NewDecoder(out),
		stdin: stdin, stderr: stderr,
	}
	res, err := s.handshake(out, command)
	if err != nil {
		s.Close()
		return nil, fmt.Errorf("connecting to %s: %w", r.Canon, err)
	}
	if res.Version != ProtocolVersion {
		s.Close()
		return nil, fmt.Errorf("incompatible remote protocol %q; expected %q", res.Version, ProtocolVersion)
	}
	if res.ArchiveRoot == "" {
		s.Close()
		return nil, errors.New("remote server did not supply its canonical archive root")
	}
	s.archiveRoot, s.bootID = res.ArchiveRoot, res.BootID
	if !strings.HasPrefix(res.RootPath, "/") {
		s.Close()
		return nil, errors.New("remote server did not supply an absolute canonical root path")
	}
	s.root.Path = res.RootPath
	return s, nil
}

// ocamlGreeting starts the line the OCaml server writes before it reads
// anything ("Unison RPC" or, without __new-rpc-mode, "Unison 2.51 ...").
const ocamlGreeting = "Unison "

// handshake pings the server command started over ssh and reports why
// nothing usable answered.
func (s *SSH) handshake(out *bufio.Reader, command string) (*WireResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ping := &WireRequest{Op: OpPing, Version: ProtocolVersion, Root: s.root.Path, Scope: s.root.Canon}
	if err := s.start(ping); err != nil {
		return nil, err
	}
	// Wait for the first bytes, then keep whatever arrived with them: gob
	// consumes the stream, so a failed decode could not show it.
	_, _ = out.Peek(len(ocamlGreeting))
	sent, _ := out.Peek(min(out.Buffered(), 80))
	if bytes.HasPrefix(sent, []byte(ocamlGreeting)) {
		return nil, fmt.Errorf("the remote command %q is the OCaml Unison, which cannot talk to %s; install %s on the remote host or name it with the servercmd preference", command, trace.Version, trace.Version)
	}
	sent = bytes.Clone(sent)
	res, err := s.recv(ping.ID)
	switch {
	case err != nil && len(sent) == 0:
		return nil, fmt.Errorf("no reply from the remote command %q: %w", command, err)
	case err != nil:
		return nil, fmt.Errorf("the remote command %q did not answer as a %s server (it sent %q); check the servercmd preference and that the remote shell prints nothing when it starts: %w", command, trace.Version, sent, err)
	case !res.OK:
		return nil, wireError(res)
	}
	return &res.Result, nil
}

func (s *SSH) Root() Root { return s.root }

// Abs joins a root-relative path to a remote absolute path (the remote
// side is POSIX: always '/'-separated).
func (s *SSH) Abs(rel string) string {
	if rel == "" {
		return s.root.Path
	}
	return strings.TrimSuffix(s.root.Path, "/") + "/" + rel
}

func (s *SSH) CentralBackupDirectory(o BackupOptions) (string, error) {
	result, err := s.rpc(&WireRequest{Op: OpBackupDirectory, Backup: o})
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(result.Directory, "/") {
		return "", errors.New("remote server did not supply an absolute backup directory")
	}
	return result.Directory, nil
}

func (s *SSH) WriteTestFile(abs string, data io.Reader) error {
	return s.writeStream(&WireRequest{Op: OpWriteTestFile, Path: abs}, data)
}

// send writes one request; caller holds s.mu.
func (s *SSH) send(req *WireRequest) error {
	if s.closed {
		return &ConnectionError{message: fmt.Sprintf("ssh connection to %s is closed", s.root.Canon)}
	}
	if err := s.enc.Encode(req); err != nil {
		return s.transportErr("send", err)
	}
	return nil
}

// recv reads one response frame; caller holds s.mu.
func (s *SSH) recv(id int) (*WireResponse, error) {
	var r WireResponse
	if err := s.dec.Decode(&r); err != nil {
		return nil, s.transportErr("recv", err)
	}
	if r.ID != id {
		return nil, s.transportErr("recv", fmt.Errorf("response id %d, want %d", r.ID, id))
	}
	return &r, nil
}

func (s *SSH) transportErr(what string, err error) error {
	message := fmt.Sprintf("ssh %s: %v: %v", s.root.Canon, what, err)
	if tail := strings.TrimSpace(s.stderr.String()); tail != "" {
		message += " (remote stderr: " + tail + ")"
	}
	return &ConnectionError{message, err}
}

// start assigns req the next ID and sends it; caller holds s.mu.
func (s *SSH) start(req *WireRequest) error {
	s.nextID++
	req.ID = s.nextID
	return s.send(req)
}

// rpc performs one single-frame round trip.
func (s *SSH) rpc(req *WireRequest) (*WireResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.start(req); err != nil {
		return nil, err
	}
	res, err := s.recv(req.ID)
	if err != nil {
		return nil, err
	}
	if !res.OK {
		return nil, wireError(res)
	}
	return &res.Result, nil
}

func (s *SSH) Tree(subpaths []string, opt *scan.Options) (map[string]*scan.Info, map[string]error, error) {
	return s.scan(&WireRequest{Op: OpTree, Subpaths: subpaths, Scan: ScanOptsToWire(opt)})
}

func (s *SSH) TreeAt(abs string, opt *scan.Options) (map[string]*scan.Info, map[string]error, error) {
	return s.scan(&WireRequest{Op: OpTreeAt, Path: abs, Scan: ScanOptsToWire(opt)})
}

func (s *SSH) scan(req *WireRequest) (map[string]*scan.Info, map[string]error, error) {
	res, err := s.rpc(req)
	if err != nil {
		return nil, nil, err
	}
	infos := res.Infos
	if infos == nil {
		// gob does not send empty maps; callers may add entries.
		infos = map[string]*scan.Info{}
	}
	errs := map[string]error{}
	for p, m := range res.Errs {
		errs[p] = errors.New(m)
	}
	return infos, errs, nil
}

func (s *SSH) Lstat(abs string) (*scan.Info, error) {
	res, err := s.rpc(&WireRequest{Op: OpLstat, Path: abs})
	if err != nil {
		return nil, err
	}
	return res.Info, nil
}

func (s *SSH) Fingerprint(abs string) (core.Fingerprint, error) {
	res, err := s.rpc(&WireRequest{Op: OpFingerprint, Path: abs})
	if err != nil {
		return core.ZeroFp, err
	}
	return res.Fp, nil
}

func (s *SSH) FingerprintPrefix(abs string, length int64) (core.Fingerprint, error) {
	res, err := s.rpc(&WireRequest{Op: OpFingerprintPrefix, Path: abs, Offset: length})
	if err != nil {
		return core.ZeroFp, err
	}
	return res.Fp, nil
}

// sshReader streams readFile frames; it holds s.mu until EOF/Close.
type sshReader struct {
	s    *SSH
	id   int    // request id frames must carry
	buf  []byte // decoded but unconsumed
	err  error  // terminal error (nil until end)
	done bool   // stream ended and mutex released
}

func (r *sshReader) Read(p []byte) (int, error) {
	if r.done {
		return 0, io.EOF
	}
	for len(r.buf) == 0 && r.err == nil {
		res, err := r.s.recv(r.id)
		if err != nil {
			r.err = err
			break
		}
		r.frame(res)
	}
	if len(r.buf) > 0 {
		n := copy(p, r.buf)
		r.buf = r.buf[n:]
		return n, nil
	}
	// Terminal: release the connection lock.
	r.done = true
	r.s.mu.Unlock()
	return 0, r.err
}

func (r *sshReader) frame(res *WireResponse) {
	switch {
	case !res.OK:
		r.err = wireError(res)
	case len(res.Result.Data) > WireChunk:
		r.err = r.s.transportErr("recv", fmt.Errorf("data frame exceeds %d bytes", WireChunk))
	default:
		r.buf = res.Result.Data
		if !res.Result.More {
			r.err = io.EOF
		}
	}
}

// Close releases the connection lock; a mid-stream close leaves unread
// frames that would corrupt the next request, so the process is killed.
func (r *sshReader) Close() error {
	if r.done {
		return nil
	}
	r.done = true
	if r.err == nil {
		r.s.killLocked()
	}
	r.s.mu.Unlock()
	return nil
}

// ReadFileAt streams a remote file; the mutex is held by the returned
// reader until it is drained or closed.
func (s *SSH) ReadFileAt(abs string, offset int64) (io.ReadCloser, error) {
	s.mu.Lock()
	req := &WireRequest{Op: OpReadFile, Path: abs, Offset: offset}
	if err := s.start(req); err != nil {
		s.mu.Unlock()
		return nil, err
	}
	res, err := s.recv(req.ID)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	if !res.OK {
		s.mu.Unlock()
		return nil, wireError(res)
	}
	r := &sshReader{s: s, id: req.ID}
	r.frame(res)
	return r, nil
}

func (s *SSH) WriteTemp(dstAbs string, data io.Reader) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.stream(&WireRequest{Op: OpWriteTemp, Path: dstAbs}, data)
	if err != nil {
		return "", err
	}
	return res.Tmp, nil
}

func (s *SSH) WritePartial(dstAbs string, offset int64, data io.Reader) error {
	return s.writeStream(&WireRequest{Op: OpWritePartial, Path: dstAbs, Offset: offset}, data)
}

func (s *SSH) writeStream(header *WireRequest, data io.Reader) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.stream(header, data)
	return err
}

// stream sends header, then data in frames of at most WireChunk bytes;
// caller holds s.mu.
func (s *SSH) stream(header *WireRequest, data io.Reader) (*WireResult, error) {
	if err := s.start(header); err != nil {
		return nil, err
	}
	id := header.ID
	buf := make([]byte, WireChunk)
	var srcErr error
	for {
		n, err := data.Read(buf)
		if n > 0 {
			if err := s.send(&WireRequest{ID: id, Data: buf[:n], More: true}); err != nil {
				return nil, err
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			srcErr = err
			break
		}
	}
	if err := s.send(&WireRequest{ID: id, Abort: srcErr != nil}); err != nil {
		return nil, err
	}
	res, err := s.recv(id)
	if err != nil {
		return nil, err
	}
	if srcErr != nil {
		return nil, srcErr
	}
	if !res.OK {
		return nil, wireError(res)
	}
	return &res.Result, nil
}

func (s *SSH) Rename(tmp, dst string) error {
	_, err := s.rpc(&WireRequest{Op: OpRename, Path: tmp, Dst: dst})
	return err
}

func (s *SSH) RemoveTmp(tmp string) error {
	_, err := s.rpc(&WireRequest{Op: OpRemoveTmp, Path: tmp})
	return err
}

func (s *SSH) Mkdir(abs string, mode os.FileMode) (*scan.Info, error) {
	res, err := s.rpc(&WireRequest{Op: OpMkdir, Path: abs, Mode: uint32(mode)})
	if err != nil {
		return nil, err
	}
	return res.Info, nil
}

func (s *SSH) Symlink(abs, target string) error {
	_, err := s.rpc(&WireRequest{Op: OpSymlink, Path: abs, Target: target})
	return err
}

func (s *SSH) RemoveAll(abs string) error {
	_, err := s.rpc(&WireRequest{Op: OpRemoveAll, Path: abs})
	return err
}

func (s *SSH) ReadXattrs(abs string, policy xattr.Specs) (string, error) {
	res, err := s.rpc(&WireRequest{Op: OpReadXattrs, Path: abs, Xattrs: policy})
	if err != nil {
		return "", err
	}
	return res.Xattrs, nil
}

func (s *SSH) SetProps(abs string, src core.Props, o *PropOpts) (*scan.Info, error) {
	res, err := s.rpc(&WireRequest{Op: OpSetProps, Path: abs, Props: src, PropOpts: PropOptsToWire(o)})
	if err != nil {
		return nil, err
	}
	return res.Info, nil
}

func (s *SSH) TempCleanup() {
	_, _ = s.rpc(&WireRequest{Op: OpTempCleanup})
}

// killLocked terminates the subprocess; caller holds s.mu.
func (s *SSH) killLocked() {
	if s.closed {
		return
	}
	s.closed = true
	s.stdin.Close()
	_ = s.cmd.Process.Kill()
	go func() { _ = s.cmd.Wait() }()
}

// Close shuts down the remote server (stdin EOF ends it) and reaps
// the ssh process.
func (s *SSH) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	// Best-effort orderly shutdown.
	_ = s.enc.Encode(&WireRequest{Op: OpQuit})
	s.stdin.Close()
	s.mu.Unlock()

	done := make(chan error, 1)
	go func() { done <- s.cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		_ = s.cmd.Process.Kill()
		<-done //nolint:errcheck // reap cmd.Wait(); the kill error is reported below
		return fmt.Errorf("ssh %s: server did not exit; killed", s.root.Canon)
	}
}
