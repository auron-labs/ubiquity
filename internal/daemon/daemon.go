// Package daemon implements the foreground daemon mode (plan §6):
// systemd/launchd-style — no forking, no PID files. One profile's
// synchronization runs are strictly serialized on a single goroutine:
// an immediate full sync at startup, then a run whenever
//
//   - a watcher notification burst settles (debounced; a Stale event
//     — lost/overflowed notifications or a backend reconnect — runs
//     immediately, since it can only be resolved by a full rescan),
//   - the `repeat` poll interval expires, or
//   - the `watchScanInterval` periodic safety rescan elapses (armed
//     only while at least one watcher is active).
//
// Events only ever SCHEDULE scans (plan requirement): reconciliation
// inside session.Run still decides what propagates — a spurious or
// self-triggered run is a no-op scan, never an unauthorized copy.
// Both local roots are watched; ssh:// roots are skipped (poll only).
// Watcher startup failures are fatal (an actionable error per plan §6);
// mid-stream watcher errors surface as Stale events and keep the
// daemon alive — the periodic rescan remains the safety net.
package daemon

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/session"
	"github.com/aaronflorey/unison-rs/internal/watch"
)

// Params are the resolved daemon settings for one profile.
type Params struct {
	// Poll is the `repeat` interval (0 = event-driven only, no polling).
	Poll time.Duration
	// Backend selects the watcher: "fsnotify" (default), "watchman",
	// or "none" (no filesystem notifications — polling only).
	Backend string
	// Rescan is the `watchScanInterval` safety-rescan period; armed
	// only while at least one watcher is active (0 = off).
	Rescan time.Duration
}

// ParseRepeat interprets the `repeat` preference:
//
//	""        -> no daemon (poll = 0; caller decides via daemon pref)
//	"watch"   -> event-driven only (poll = 0)
//	"watch+N" -> events plus an N-second poll
//	"N"       -> N-second poll (watchers still active unless
//	             watchBackend = "none")
func ParseRepeat(s string) (poll time.Duration, err error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	invalid := fmt.Errorf("option `-repeat' expects a number of seconds, 'watch', or 'watch+N' (got %q)", s)
	if rest, ok := strings.CutPrefix(s, "watch"); ok {
		if rest == "" {
			return 0, nil
		}
		n, err := strconv.Atoi(strings.TrimPrefix(rest, "+"))
		if !strings.HasPrefix(rest, "+") || err != nil || n < 0 {
			return 0, invalid
		}
		return time.Duration(n) * time.Second, nil
	}
	if strings.HasPrefix(s, "+") || strings.HasPrefix(s, "-") {
		return 0, invalid
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, invalid
	}
	return time.Duration(n) * time.Second, nil
}

// debounce is the event-coalescing window: a burst of notifications
// collapses into a single run.
const debounce = 200 * time.Millisecond

// Loop runs the foreground daemon until ctx is cancelled, reusing s for
// every run (session.Run is re-entrant and mutates no Settings state).
// out/errw receive the normal sync output and diagnostics (slog)
// respectively. Returns the last completed run's exit code, or 0 when
// none ran.
func Loop(ctx context.Context, p Params, s *session.Settings, out, errw io.Writer) int {
	log := slog.New(slog.NewTextHandler(errw, nil))

	// Watchers start BEFORE the initial sync so notifications during
	// the first run are queued rather than missed. Remote (ssh://)
	// roots are not watchable — they rely on the poll interval.
	events := make(chan watch.Event, 512)
	var backends []watch.Backend
	var wg sync.WaitGroup
	if p.Backend != "none" {
		for _, r := range [2]replica.Root{s.R1, s.R2} {
			if r.Kind != replica.LocalKind {
				log.Info("remote root is not watched; it relies on the poll interval",
					"root", r.Canon)
				continue
			}
			b, err := watch.New(p.Backend, r.Path)
			if err != nil {
				for _, b2 := range backends {
					b2.Close()
				}
				fmt.Fprintf(errw, "daemon: cannot watch %s with backend %q: %v\n",
					r.Canon, p.Backend, err)
				return core.ExitFatal
			}
			backends = append(backends, b)
			log.Info("watching root", "root", r.Canon, "backend", p.Backend)
			ch := b.Events()
			wg.Go(func() {
				for {
					select {
					case e, ok := <-ch:
						if !ok {
							return
						}
						select {
						case events <- e:
						case <-ctx.Done():
							return
						}
					case <-ctx.Done():
						return
					}
				}
			})
		}
	}
	defer func() {
		for _, b := range backends {
			b.Close()
		}
		wg.Wait()
	}()

	last := 0
	run := func(reason string) {
		log.Info("sync run starting", "trigger", reason)
		code := session.Run(ctx, s, out, errw)
		if ctx.Err() != nil {
			// The run was interrupted by shutdown — its code is not
			// a completed run's result; keep the previous one.
			log.Info("sync run interrupted by shutdown")
			return
		}
		last = code
		log.Info("sync run finished", "exit", code)
	}

	run("startup")
	schedule(ctx, p, events, len(backends) > 0, run, log)
	return last
}

// schedule is the daemon's trigger loop: serialized runs on the
// calling goroutine, coalescing event bursts into one run per debounce
// window. watching reports whether any watcher is active (gates the
// periodic rescan). Returns when ctx is cancelled.
func schedule(ctx context.Context, p Params, events <-chan watch.Event, watching bool,
	run func(reason string), log *slog.Logger,
) {
	var pollT, rescanT, debT *time.Timer
	var pollC, rescanC, debC <-chan time.Time
	stopTimer := func(t **time.Timer, c *<-chan time.Time) {
		if *t != nil {
			(*t).Stop()
		}
		*c = nil
	}
	startTimer := func(t **time.Timer, d time.Duration) <-chan time.Time {
		if *t == nil {
			*t = time.NewTimer(d)
		} else {
			(*t).Reset(d)
		}
		return (*t).C
	}
	armTimers := func() {
		// Poll/rescan measure from the END of the previous run
		// (upstream sleeps between runs too).
		if p.Poll > 0 {
			pollC = startTimer(&pollT, p.Poll)
		}
		if p.Rescan > 0 && watching {
			rescanC = startTimer(&rescanT, p.Rescan)
		}
	}
	armTimers()

	for {
		select {
		case <-ctx.Done():
			stopTimer(&debT, &debC)
			log.Info("shutting down")
			return
		case e := <-events:
			if e.Stale {
				// Lost/overflowed notifications or a backend
				// reconnect: only a full rescan can be trusted.
				if e.Err != nil {
					log.Warn("watcher failed; running full rescan", "err", e.Err)
				} else {
					log.Warn("watcher reported lost events; running full rescan")
				}
				stopTimer(&debT, &debC)
				run("stale")
				armTimers()
				continue
			}
			// Coalesce: (re)start the debounce window; the burst
			// collapses into a single run.
			debC = startTimer(&debT, debounce)
		case <-debC:
			debC = nil
			run("events")
			armTimers()
		case <-pollC:
			run("poll")
			armTimers()
		case <-rescanC:
			run("rescan")
			armTimers()
		}
	}
}
