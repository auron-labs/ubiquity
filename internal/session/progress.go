package session

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
)

// progressMeter is the transient status line of uitext.ml's propagation
// (Util.set_infos). It lives on the standard output without a newline; each
// action-log message first erases it and then restores it.
type progressMeter struct {
	out               io.Writer
	enabled           bool
	current           string
	totalItems        int
	totalBytes        int64
	itemsDone         int
	bytesDone         int64
	lastShown         time.Time
	itemsWhenLastShow int
}

func newProgressMeter(out io.Writer, items []core.ReconItem, enabled bool) *progressMeter {
	p := &progressMeter{out: out, enabled: enabled}
	for _, it := range items {
		if it.Skipped() {
			continue
		}
		p.totalItems++
		p.totalBytes += transferBytes(it)
	}
	return p
}

func (p *progressMeter) write(s string) {
	if p.enabled {
		_, _ = io.WriteString(p.out, s)
	}
}

func (p *progressMeter) erase() {
	if p.current != "" {
		p.write("\r" + strings.Repeat(" ", len(p.current)) + "\r")
	}
}

func (p *progressMeter) set(line string) {
	if !p.enabled || line == p.current {
		return
	}
	p.erase()
	p.current = line
	p.write(line)
}

// around runs a write to the action log with the meter erased.
func (p *progressMeter) around(write func() error) error {
	p.erase()
	err := write()
	p.write(p.current)
	return err
}

func (p *progressMeter) start()  { p.set("Starting...") }
func (p *progressMeter) finish() { p.set("") }

func (p *progressMeter) addBytes(n int64) {
	if n > 0 {
		p.bytesDone += n
		p.show()
	}
}

func (p *progressMeter) itemDone() {
	p.itemsDone++
	p.show()
}

// show redraws the meter at most every 100 ms unless an item completed.
func (p *progressMeter) show() {
	now := time.Now()
	if !p.lastShown.IsZero() && now.Sub(p.lastShown) < 100*time.Millisecond && p.itemsWhenLastShow == p.itemsDone {
		return
	}
	p.lastShown, p.itemsWhenLastShow = now, p.itemsDone
	// Each item counts as one byte so empty transfers still advance.
	percent := 100.0
	if total := p.totalBytes + int64(p.totalItems); total != 0 {
		percent = min(100, max(0, float64(p.bytesDone+int64(p.itemsDone))*100/float64(total)))
	}
	remaining := "--:--"
	if percent >= 100 {
		remaining = "00:00:00"
	}
	p.set(fmt.Sprintf("%3d%%  %d/%d  (%s of %s)  %s ETA", int(percent), p.itemsDone, p.totalItems,
		logBytes(p.bytesDone), logBytes(p.totalBytes), remaining))
}
