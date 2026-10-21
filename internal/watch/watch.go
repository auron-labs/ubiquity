// Package watch provides filesystem event backends for daemon mode
// (plan §6). Backends emit notifications only — they schedule scans,
// never authorize operations. A missed/broken stream yields a Stale
// event forcing a full rescan.
package watch

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/fsnotify/fsnotify"
)

// Event is a filesystem notification. Stale=true means events were lost
// or the backend reconnected; consumers must do a FULL rescan.
// Path is relative to the watched root ("" = root itself).
type Event struct {
	Path  string
	Stale bool
}

// Backend is a source of filesystem events for one root.
type Backend interface {
	Events() <-chan Event
	Close() error
}

// New returns a backend for root: "fsnotify" (default) or "watchman".
func New(kind, root string) (Backend, error) {
	switch kind {
	case "", "fsnotify":
		backend, err := newFSNotify(root)
		if err != nil {
			return nil, err
		}
		return backend, nil
	case "watchman":
		backend, err := newWatchman(root)
		if err != nil {
			return nil, err
		}
		return backend, nil
	default:
		return nil, fmt.Errorf("unknown watch backend %q", kind)
	}
}

// isTmp mirrors Unison's temp-file convention (.unison.*.unison.tmp);
// events for our own temps are dropped to avoid self-trigger loops.
func isTmp(name string) bool { return core.IsTempName(filepath.ToSlash(name)) }

// ---------------- fsnotify ----------------

type fsBackend struct {
	w    *fsnotify.Watcher
	root string
	out  chan Event
	mu   sync.Mutex
	dirs map[string]bool
	done chan struct{}
	wg   sync.WaitGroup
}

func newFSNotify(root string) (*fsBackend, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	b := &fsBackend{w: w, root: root, out: make(chan Event, 256),
		dirs: map[string]bool{}, done: make(chan struct{})}
	if err := b.addRecursive(root); err != nil {
		w.Close()
		return nil, err
	}
	b.wg.Add(1)
	go b.loop()
	return b, nil
}

func (b *fsBackend) addRecursive(dir string) error {
	return filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return nil
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		if !b.dirs[p] {
			if err := b.w.Add(p); err != nil {
				return err
			}
			b.dirs[p] = true
		}
		return nil
	})
}

// forget removes descriptors and cached names for a deleted/moved subtree.
// A later creation at the same path must register a new inode watch.
func (b *fsBackend) forget(dir string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.dirs[dir] {
		return
	}
	for p := range b.dirs {
		if p == dir || strings.HasPrefix(p, dir+string(filepath.Separator)) {
			b.w.Remove(p)
			delete(b.dirs, p)
		}
	}
}

func (b *fsBackend) rel(p string) string {
	r, err := filepath.Rel(b.root, p)
	if err != nil || r == "." {
		return ""
	}
	return filepath.ToSlash(r)
}

func (b *fsBackend) loop() {
	defer b.wg.Done()
	for {
		select {
		case <-b.done:
			return
		case ev, ok := <-b.w.Events:
			if !ok {
				return
			}
			if isTmp(ev.Name) {
				continue
			}
			if ev.Op&(fsnotify.Remove|fsnotify.Rename) != 0 {
				b.forget(ev.Name)
			}
			// Watch newly created directories recursively.
			if ev.Op&fsnotify.Create != 0 {
				if info, err := os.Lstat(ev.Name); err == nil && info.IsDir() {
					b.addRecursive(ev.Name)
				}
			}
			if ev.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Remove|fsnotify.Rename) != 0 {
				select {
				case b.out <- Event{Path: b.rel(ev.Name)}:
				default: // queue full => caller will rescan anyway
					select {
					case b.out <- Event{Stale: true}:
					default:
					}
				}
			}
		case err, ok := <-b.w.Errors:
			if !ok {
				return
			}
			_ = err
			select {
			case b.out <- Event{Stale: true}:
			default:
			}
		}
	}
}

func (b *fsBackend) Events() <-chan Event { return b.out }

func (b *fsBackend) Close() error {
	close(b.done)
	err := b.w.Close()
	b.wg.Wait()
	return err
}

// ---------------- watchman ----------------

// watchmanBackend drives the installed `watchman` binary:
//
//	watchman watch-project <root>           (one-shot, gets watch name)
//	watchman -j -p   (persistent JSON stream: commands in, results +
//	                  subscription PDUs out)
//
// On stream EOF/error it emits a Stale event and reconnects.
type watchmanBackend struct {
	root string
	out  chan Event
	done chan struct{}
	wg   sync.WaitGroup
	cmd  *exec.Cmd
	mu   sync.Mutex
}

func newWatchman(root string) (*watchmanBackend, error) {
	if _, err := exec.LookPath("watchman"); err != nil {
		return nil, fmt.Errorf("watchman not installed: %w", err)
	}
	b := &watchmanBackend{root: root, out: make(chan Event, 256),
		done: make(chan struct{})}
	cmd, in, dec, err := b.subscribe()
	if err != nil {
		return nil, fmt.Errorf("watchman startup: %w", err)
	}
	b.cmd = cmd
	b.wg.Add(1)
	go b.loop(cmd, in, dec)
	return b, nil
}

type watchProjectReply struct {
	Watch        string `json:"watch"`
	RelativePath string `json:"relative_path"`
	Error        string `json:"error"`
}

func watchProject(ctx context.Context, root string) (*watchProjectReply, error) {
	cmd := exec.CommandContext(ctx, "watchman", "watch-project", root)
	var diagnostics bytes.Buffer
	cmd.Stderr = &diagnostics
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("watch-project: %w: %s", err, diagnostics.String())
	}
	var r watchProjectReply
	if err := json.Unmarshal(out, &r); err != nil {
		return nil, err
	}
	if r.Error != "" {
		return nil, fmt.Errorf("watch-project: %s", r.Error)
	}
	return &r, nil
}

// subscribe opens `watchman -j -p` and issues a subscription.
func (b *watchmanBackend) subscribe() (*exec.Cmd, io.WriteCloser, *json.Decoder, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	go func() {
		select {
		case <-b.done:
			cancel()
		case <-ctx.Done():
		}
	}()
	wp, err := watchProject(ctx, b.root)
	if err != nil {
		return nil, nil, nil, err
	}
	cmd := exec.Command("watchman", "-j", "-p")
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, nil, err
	}
	po, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, nil, err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, nil, nil, err
	}
	sub := map[string]interface{}{
		// All synchronizable types matter: empty directories and symlinks
		// must schedule scans just as regular files do.
		"expression": []interface{}{"not", []interface{}{"match", ".unison.*.unison.tmp", "basename", map[string]interface{}{"includedotfiles": true}}},
		"fields":     []string{"name"},
	}
	if wp.RelativePath != "" {
		sub["relative_root"] = wp.RelativePath
	}
	line, _ := json.Marshal([]interface{}{"subscribe", wp.Watch, "unison-rs", sub})
	if _, err := in.Write(append(line, '\n')); err != nil {
		cmd.Process.Kill()
		return nil, nil, nil, err
	}
	dec := json.NewDecoder(bufio.NewReader(po))
	ack := make(chan error, 1)
	go func() {
		for {
			var reply struct {
				Subscribe string `json:"subscribe"`
				Error     string `json:"error"`
			}
			if err := dec.Decode(&reply); err != nil {
				ack <- err
				return
			}
			if reply.Error != "" {
				ack <- fmt.Errorf("subscribe: %s", reply.Error)
				return
			}
			if reply.Subscribe == "unison-rs" {
				ack <- nil
				return
			}
		}
	}()
	select {
	case err := <-ack:
		if err == nil {
			return cmd, in, dec, nil
		}
		in.Close()
		cmd.Process.Kill()
		cmd.Wait()
		return nil, nil, nil, err
	case <-ctx.Done():
		in.Close()
		cmd.Process.Kill()
		cmd.Wait()
		<-ack
		return nil, nil, nil, fmt.Errorf("waiting for subscription acknowledgement: %w", ctx.Err())
	}
}

func (b *watchmanBackend) emit(e Event) {
	select {
	case b.out <- e:
	default:
		select {
		case b.out <- Event{Stale: true}:
		default:
		}
	}
}

func (b *watchmanBackend) loop(cmd *exec.Cmd, in io.WriteCloser, dec *json.Decoder) {
	defer b.wg.Done()
	backoff := 100 * time.Millisecond
	for {
		if cmd == nil {
			select {
			case <-b.done:
				return
			default:
			}
			var err error
			cmd, in, dec, err = b.subscribe()
			if err != nil {
				b.emit(Event{Stale: true})
				if !sleepOrDone(b.done, backoff) {
					return
				}
				backoff = min(backoff*2, 10*time.Second)
				continue
			}
		}
		b.mu.Lock()
		b.cmd = cmd
		select {
		case <-b.done:
			b.mu.Unlock()
			in.Close()
			cmd.Process.Kill()
			cmd.Wait()
			return
		default:
		}
		b.mu.Unlock()
		backoff = 100 * time.Millisecond
		dead := b.readStream(dec)
		in.Close()
		cmd.Process.Kill()
		cmd.Wait()
		b.mu.Lock()
		b.cmd = nil
		b.mu.Unlock()
		cmd, in, dec = nil, nil, nil
		if !dead {
			return
		}
		b.emit(Event{Stale: true})
		if !sleepOrDone(b.done, backoff) {
			return
		}
	}
}

// readStream decodes subscription PDUs until EOF (watchman emits
// pretty-printed multi-line JSON; Decoder handles the stream).
// Returns false when done was closed (clean shutdown).
func (b *watchmanBackend) readStream(dec *json.Decoder) (dead bool) {
	for {
		select {
		case <-b.done:
			return false
		default:
		}
		var pdu struct {
			Subscription string            `json:"subscription"`
			Canceled     bool              `json:"canceled"`
			Files        []json.RawMessage `json:"files"`
			Error        string            `json:"error"`
			Fresh        bool              `json:"is_fresh_instance"`
			Warning      string            `json:"warning"`
		}
		if err := dec.Decode(&pdu); err != nil {
			return true
		}
		if pdu.Error != "" {
			return true
		}
		if pdu.Subscription != "unison-rs" {
			continue
		}
		if pdu.Canceled {
			return true
		}
		if pdu.Fresh || pdu.Warning != "" {
			b.emit(Event{Stale: true})
		}

		for _, raw := range pdu.Files {
			// 4.9 returns strings; newer versions return
			// {"name": ...} objects — accept both.
			var name string
			var obj struct {
				Name string `json:"name"`
			}
			if json.Unmarshal(raw, &name) != nil {
				if json.Unmarshal(raw, &obj) == nil {
					name = obj.Name
				}
			}
			if name != "" && !isTmp(name) {
				b.emit(Event{Path: filepath.ToSlash(name)})
			}
		}
	}
}

func sleepOrDone(done <-chan struct{}, d time.Duration) bool {
	select {
	case <-done:
		return false
	case <-time.After(d):
		return true
	}
}

func (b *watchmanBackend) Events() <-chan Event { return b.out }

func (b *watchmanBackend) Close() error {
	close(b.done)
	b.mu.Lock()
	if b.cmd != nil && b.cmd.Process != nil {
		b.cmd.Process.Kill()
	}
	b.mu.Unlock()
	b.wg.Wait()
	return nil
}
