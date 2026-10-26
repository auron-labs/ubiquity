package replica

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/xattr"
)

// SSH is a Target over a `unison -server` subprocess reached through
// the system ssh executable. Requests are serialized over stdin;
// responses read from stdout. The server must never write anything but
// protocol frames to stdout.
type SSH struct {
	root        string // remote absolute path
	canon       string // canonical ssh:// URI
	archiveRoot string
	cmd         *exec.Cmd
	enc         *json.Encoder
	dec         *json.Decoder
	stdin       io.WriteCloser
	stderr      *capBuf
	mu          sync.Mutex
	nextID      int
	closed      bool
}

func (s *SSH) Backup(root, path, abs string, o BackupOptions) error {
	_, err := s.rpc("backup", func(r *WireRequest) { r.Root, r.Path, r.Src, r.Backup = root, path, abs, &o })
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

// shellQuote single-quotes s for the remote shell.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// splitShellWords splits s on unquoted whitespace, honoring shell
// quoting: 'literal', "literal with \" and \\ escapes", and \x escapes.
// Upstream runs the ssh command line through a shell, so sshargs like
// `-o "ProxyCommand nc -x %h %p"` must tokenize the same way here even
// though we exec ssh directly.
func splitShellWords(s string) ([]string, error) {
	var out []string
	var cur strings.Builder
	open := false // cur holds a (possibly empty) word
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			if open {
				out = append(out, cur.String())
				cur.Reset()
				open = false
			}
			i++
		case c == '\\':
			i++
			if i >= len(s) {
				return nil, fmt.Errorf("sshargs: trailing backslash")
			}
			cur.WriteByte(s[i])
			open = true
			i++
		case c == '\'':
			i++
			for i < len(s) && s[i] != '\'' {
				cur.WriteByte(s[i])
				i++
			}
			if i >= len(s) {
				return nil, fmt.Errorf("sshargs: unterminated single quote")
			}
			i++
			open = true
		case c == '"':
			i++
			for i < len(s) && s[i] != '"' {
				if s[i] == '\\' && i+1 < len(s) &&
					(s[i+1] == '"' || s[i+1] == '\\' || s[i+1] == '$' || s[i+1] == '`') {
					i++
				}
				cur.WriteByte(s[i])
				i++
			}
			if i >= len(s) {
				return nil, fmt.Errorf("sshargs: unterminated double quote")
			}
			i++
			open = true
		default:
			cur.WriteByte(c)
			open = true
			i++
		}
	}
	if open {
		out = append(out, cur.String())
	}
	return out, nil
}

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
		var err error
		exe, err = os.Executable()
		if err != nil {
			return nil, fmt.Errorf("servercmd: cannot resolve own executable: %w", err)
		}
	}
	// servercmd names the remote executable (reference semantics); the
	// server flag is appended here. addversionno is a documented no-op:
	// the protocol version is negotiated by ping, not by exe name.
	remoteCmd := shellQuote(exe) + " -server"

	var argv []string
	argv = append(argv, "-e", "none")
	if r.User != "" {
		argv = append(argv, "-l", r.User)
	}
	if r.Port != "" {
		argv = append(argv, "-p", r.Port)
	}
	extra, err := splitShellWords(o.SSHArgs)
	if err != nil {
		return nil, err
	}
	argv = append(argv, extra...)
	argv = append(argv, r.Host, remoteCmd)

	if os.Getenv("UNISON_DEBUG_SSH") != "" {
		fmt.Fprintf(os.Stderr, "ssh argv: %s %q\n", sshcmd, argv)
	}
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
	s := &SSH{
		root: r.Path, canon: r.Canon, cmd: cmd,
		enc: json.NewEncoder(stdin), dec: json.NewDecoder(stdout),
		stdin: stdin, stderr: stderr,
	}
	// Verify the remote end speaks our protocol before proceeding.
	res, err := s.rpc("ping", func(req *WireRequest) { req.Version, req.Root = ProtocolVersion, r.Path })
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
		return nil, fmt.Errorf("remote server did not supply its canonical archive root")
	}
	s.archiveRoot = res.ArchiveRoot
	return s, nil
}

// Abs joins a root-relative path to a remote absolute path (the remote
// side is POSIX: always '/'-separated).
func (s *SSH) Abs(rel string) string {
	if rel == "" {
		return s.root
	}
	return strings.TrimSuffix(s.root, "/") + "/" + rel
}

// Canon returns the canonical ssh:// URI.
func (s *SSH) Canon() string { return s.canon }

// send writes one request; caller holds s.mu.
func (s *SSH) send(req *WireRequest) error {
	if s.closed {
		return fmt.Errorf("ssh connection to %s is closed", s.canon)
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
	tail := strings.TrimSpace(s.stderr.String())
	if tail != "" {
		return fmt.Errorf("ssh %s: %v: %v (remote stderr: %s)", s.canon, what, err, tail)
	}
	return fmt.Errorf("ssh %s: %v: %w", s.canon, what, err)
}

// rpc performs one single-frame round trip; extra request fields are
// merged via fn.
func (s *SSH) rpc(op string, fill func(*WireRequest)) (*WireResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	req := &WireRequest{ID: s.nextID, Op: op}
	if fill != nil {
		fill(req)
	}
	if err := s.send(req); err != nil {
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

// Tree runs the scan server-side.
func (s *SSH) Tree(subpaths []string, opt *scan.Options) (map[string]*scan.Info, map[string]error, error) {
	return s.scanAt(s.root, subpaths, opt)
}
func (s *SSH) TreeAt(abs string, opt *scan.Options) (map[string]*scan.Info, map[string]error, error) {
	return s.scanAt(abs, nil, opt)
}
func (s *SSH) scanAt(root string, subpaths []string, opt *scan.Options) (map[string]*scan.Info, map[string]error, error) {
	res, err := s.rpc("scan", func(req *WireRequest) {
		req.Root = root
		req.Subpaths = subpaths
		req.Opts = ScanOptsToWire(opt)
	})
	if err != nil {
		return nil, nil, err
	}
	infos := InfosFromWire(res.Infos)
	errs := map[string]error{}
	for p, m := range res.Errs {
		errs[p] = fmt.Errorf("%s", m)
	}
	return infos, errs, nil
}

// Lstat stats one remote absolute path.
func (s *SSH) Lstat(abs string) (*scan.Info, error) {
	res, err := s.rpc("lstat", func(req *WireRequest) { req.Path = abs })
	if err != nil {
		return nil, err
	}
	if !res.Exists {
		return nil, &os.PathError{Op: "lstat", Path: abs, Err: os.ErrNotExist}
	}
	return InfoFromWire(res.Info), nil
}

// Fingerprint hashes a remote file's contents (computed server-side).
func (s *SSH) Fingerprint(abs string) (core.Fingerprint, error) {
	return s.fingerprint(abs, 0, false)
}

func (s *SSH) FingerprintPrefix(abs string, length int64) (core.Fingerprint, error) {
	return s.fingerprint(abs, length, true)
}

func (s *SSH) fingerprint(abs string, length int64, prefix bool) (core.Fingerprint, error) {
	op := "fingerprint"
	if prefix {
		op = "fingerprintPrefix"
	}
	res, err := s.rpc(op, func(req *WireRequest) { req.Path, req.Offset = abs, length })
	if err != nil {
		return core.ZeroFp, err
	}
	b, err := hex.DecodeString(res.Fp)
	if err != nil || len(b) != 32 {
		return core.ZeroFp, fmt.Errorf("bad fingerprint reply for %s", abs)
	}
	var fp core.Fingerprint
	copy(fp[:], b)
	return fp, nil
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
		if !res.OK {
			r.err = wireError(res)
			break
		}
		if res.Result.Data != "" {
			b, err := base64.StdEncoding.DecodeString(res.Result.Data)
			if err != nil {
				r.err = err
				break
			}
			r.buf = b
		}
		if !res.Result.More {
			r.err = io.EOF
		}
	}
	if len(r.buf) > 0 {
		n := copy(p, r.buf)
		r.buf = r.buf[n:]
		return n, nil
	}
	// Terminal: release the connection lock.
	r.done = true
	r.s.mu.Unlock()
	if r.err == nil {
		r.err = io.EOF
	}
	return 0, r.err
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

// ReadFile streams a remote file; the mutex is held by the returned
// reader until it is drained or closed.
func (s *SSH) ReadFile(abs string) (io.ReadCloser, error) {
	return s.ReadFileAt(abs, 0)
}

func (s *SSH) ReadFileAt(abs string, offset int64) (io.ReadCloser, error) {
	s.mu.Lock()
	s.nextID++
	req := &WireRequest{ID: s.nextID, Op: "readFile", Path: abs, Offset: offset}
	if err := s.send(req); err != nil {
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
	// First frame already read.
	if res.Result.Data != "" {
		b, err := base64.StdEncoding.DecodeString(res.Result.Data)
		if err != nil {
			s.mu.Unlock()
			return nil, err
		}
		r.buf = b
	}
	if !res.Result.More {
		r.err = io.EOF
	}
	return r, nil
}

// WriteTemp streams data into a remote temp file next to dstAbs.
func (s *SSH) WriteTemp(dstAbs string, data io.Reader) (string, error) {
	return s.writeTemp(dstAbs, 0, false, data)
}

func (s *SSH) WritePartial(dstAbs string, offset int64, data io.Reader) (string, error) {
	tmp, err := s.writeTemp(dstAbs, offset, true, data)
	if err != nil {
		return PartialName(s.Canon(), dstAbs), err
	}
	return tmp, nil
}

func (s *SSH) writeTemp(dstAbs string, offset int64, resume bool, data io.Reader) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	id := s.nextID
	buf := make([]byte, wireChunk)
	failed := false
	var srcErr error
	for {
		n, rerr := data.Read(buf)
		if n > 0 {
			req := &WireRequest{ID: id, Op: "writeTemp", Dst: dstAbs, Scope: s.canon, Resume: resume, Offset: offset,
				Data: base64.StdEncoding.EncodeToString(buf[:n]), More: true}
			if err := s.send(req); err != nil {
				return "", err
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			failed = true
			srcErr = rerr
			break
		}
	}
	last := &WireRequest{ID: id, Op: "writeTemp", Dst: dstAbs, Scope: s.canon, Resume: resume, Offset: offset}
	if failed {
		last.Abort = true
	}
	if err := s.send(last); err != nil {
		return "", err
	}
	res, err := s.recv(id)
	if err != nil {
		return "", err
	}
	if !res.OK {
		return "", wireError(res)
	}
	if failed {
		return "", srcErr
	}
	return res.Result.Tmp, nil
}

// Rename atomically replaces dst with tmp on the remote.
func (s *SSH) Rename(tmp, dst string) error {
	_, err := s.rpc("rename", func(req *WireRequest) {
		req.Src = tmp
		req.Dst = dst
	})
	return err
}

// RemoveTmp removes a remote temp file.
func (s *SSH) RemoveTmp(tmp string) error {
	_, err := s.rpc("removeTmp", func(req *WireRequest) { req.Path = tmp })
	return err
}

// Mkdir creates a remote directory (recursively) and returns its Info.
func (s *SSH) Mkdir(abs string, mode os.FileMode) (*scan.Info, error) {
	res, err := s.rpc("mkdir", func(req *WireRequest) {
		req.Path = abs
		req.Mode = uint32(mode)
	})
	if err != nil {
		return nil, err
	}
	return InfoFromWire(res.Info), nil
}

// Symlink creates a remote symlink at abs.
func (s *SSH) Symlink(abs, target string) error {
	_, err := s.rpc("symlink", func(req *WireRequest) {
		req.Path = abs
		req.Target = target
	})
	return err
}

// RemoveAll deletes a remote path recursively.
func (s *SSH) RemoveAll(abs string) error {
	_, err := s.rpc("removeAll", func(req *WireRequest) { req.Path = abs })
	return err
}

// SetProps applies synced props remotely and returns the post Info.
func (s *SSH) ReadXattrs(abs string, policy xattr.Specs) (string, error) {
	res, err := s.rpc("xattrs", func(req *WireRequest) { req.Path = abs; req.XattrOpts = policy })
	if err != nil {
		return "", err
	}
	return res.Xattrs, nil
}

func (s *SSH) SetProps(abs string, src core.Props, o *PropOpts) (*scan.Info, error) {
	res, err := s.rpc("setprops", func(req *WireRequest) {
		req.Path = abs
		req.Props = PropsToWire(&src)
		req.POpts = PropOptsToWire(o)
	})
	if err != nil {
		return nil, err
	}
	return InfoFromWire(res.Info), nil
}

// TempCleanup removes stale temp files under the remote root.
func (s *SSH) TempCleanup() {
	_, _ = s.rpc("tempCleanup", func(req *WireRequest) { req.Root = s.root; req.Scope = s.canon })
}

// killLocked terminates the subprocess; caller holds s.mu.
func (s *SSH) killLocked() {
	if s.closed {
		return
	}
	s.closed = true
	s.stdin.Close()
	s.cmd.Process.Kill()
	go s.cmd.Wait()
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
	_ = s.enc.Encode(&WireRequest{Op: "quit"})
	s.stdin.Close()
	s.mu.Unlock()

	done := make(chan error, 1)
	go func() { done <- s.cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		s.cmd.Process.Kill()
		<-done
		return fmt.Errorf("ssh %s: server did not exit; killed", s.canon)
	}
}
