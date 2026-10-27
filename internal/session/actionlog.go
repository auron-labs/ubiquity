package session

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/trace"
)

// Keep the fatal diagnostic for the action log without buffering a run's
// progress output. fmt writes each diagnostic in a single Write call.
type diagnosticWriter struct {
	io.Writer
	last string
}

func (w *diagnosticWriter) Write(p []byte) (int, error) {
	w.last = string(p)
	return w.Writer.Write(p)
}

func plannedLog(s *Settings, items []core.ReconItem, t1, t2 replica.Target) string {
	if s.Terse || len(items) == 0 {
		return ""
	}
	updates, skipped := 0, 0
	var bytes [2]int64
	for _, it := range items {
		if it.Problem != "" || it.Direction == core.Conflict {
			skipped++
			continue
		}
		updates++
		if it.Move != nil {
			side := 1
			if it.Direction == core.Replica2ToReplica1 {
				side = 0
			}
			bytes[side] += it.MoveLength()
			continue
		}
		src, dst, side := it.Rc1, it.Rc2, 1
		if it.Direction == core.Replica2ToReplica1 {
			src, dst, side = it.Rc2, it.Rc1, 0
		}
		if it.Direction == core.MergeDir || src.Status == core.Deleted || src.Typ == core.Absent ||
			((src.Status == core.Unchanged || src.Status == core.PropsChanged) && (dst.Status == core.Unchanged || dst.Status == core.PropsChanged)) {
			continue
		}
		bytes[side] += src.Size
	}
	labels := [2]string{t1.Abs(""), t2.Abs("")}
	_, remote1 := t1.(*replica.SSH)
	_, remote2 := t2.(*replica.SSH)
	if remote1 || remote2 {
		for i, target := range []replica.Target{t1, t2} {
			labels[i] = "local"
			if _, remote := target.(*replica.SSH); remote {
				labels[i] = strings.SplitN(strings.TrimPrefix(replica.ArchiveRoot(target, ""), "//"), "/", 2)[0]
			}
		}
	} else if labels[0] != "/" && labels[1] != "/" {
		// Least distinguishing path suffixes (Fspath.differentSuffix).
		n := 1
		for n <= len(labels[0]) && n <= len(labels[1]) && labels[0][len(labels[0])-n] == labels[1][len(labels[1])-n] {
			n++
		}
		for i, label := range labels {
			if n <= len(label) {
				if slash := strings.LastIndexByte(label[:len(label)-n+1], '/'); slash >= 0 {
					labels[i] = label[slash+1:]
				}
			}
		}
	}
	return fmt.Sprintf("\n%d items will be synced, %d skipped\n%s to be synced from %s to %s\n%s to be synced from %s to %s\n", updates, skipped,
		logBytes(bytes[1]), labels[0], labels[1], logBytes(bytes[0]), labels[1], labels[0])
}

func logBytes(n int64) string {
	switch {
	case n > 1048051711:
		return fmt.Sprintf("%.2f GiB", float64(n)/(1<<30))
	case n > 104805171:
		return fmt.Sprintf("%.0f MiB", float64(n)/(1<<20))
	case n > 1023487:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n > 102348:
		return fmt.Sprintf("%.0f KiB", float64(n)/(1<<10))
	case n > 999:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func transportMessage(s *Settings, now time.Time, start bool, elapsed time.Duration) string {
	stamp := fmt.Sprintf("%s.%02d on %s", now.Format("15:04:05"), now.Nanosecond()/10000000, now.Format("02 Jan 2006"))
	if start {
		message := trace.Version + " started propagating changes at " + stamp + "\n"
		if !s.Terse && !s.Batch {
			message = "\n\n" + message
		}
		return message
	}
	message := fmt.Sprintf("%s finished propagating changes at %s, %.3f s\n", trace.Version, stamp, elapsed.Seconds())
	if !s.Terse && !s.Batch {
		message += "\n\n"
	}
	return message
}

func actionMessages(it core.ReconItem, t1, t2 replica.Target) (begin, end string) {
	if it.Problem != "" {
		return fmt.Sprintf("[ERROR] Skipping %s\n  %s\n", it.PathFor(1), it.Problem), ""
	}
	if it.Direction == core.Conflict {
		return fmt.Sprintf("[CONFLICT] Skipping %s\n  %s\n", it.PathFor(1), it.Reason), ""
	}
	if it.Move != nil {
		return "", ""
	}
	if it.Direction == core.MergeDir {
		return "", ""
	}
	src, dst, from, to, side := it.Rc1, it.Rc2, t1, t2, 2
	if it.Direction == core.Replica2ToReplica1 {
		src, dst, from, to, side = it.Rc2, it.Rc1, t2, t1, 1
	}
	root := func(t replica.Target) string {
		if _, remote := t.(*replica.SSH); remote {
			return replica.ArchiveRoot(t, "")
		}
		return t.Abs("")
	}
	path := it.PathFor(side)
	verb := "Copying "
	switch {
	case src.Status == core.Deleted || src.Typ == core.Absent:
		short := "Deleting " + path
		return "[BGN] " + short + " from " + root(to) + "\n", "[END] " + short + "\n"
	case (src.Status == core.Unchanged || src.Status == core.PropsChanged) &&
		(dst.Status == core.Unchanged || dst.Status == core.PropsChanged):
		verb = "Copying properties for "
	case src.Typ == core.File && dst.Typ == core.File:
		verb = "Updating file "
	}
	short := verb + path
	return "[BGN] " + short + " from " + root(from) + " to " + root(to) + "\n", "[END] " + short + "\n"
}
