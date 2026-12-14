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

func (r *syncRun) plannedLog(items []core.ReconItem) string {
	if r.Terse || len(items) == 0 {
		return ""
	}
	updates, skipped := 0, 0
	var bytes [2]int64
	for _, it := range items {
		if it.Skipped() {
			skipped++
			continue
		}
		updates++
		// bytes[0] counts transfers from replica 1, bytes[1] from replica 2.
		src, _ := it.Sides()
		bytes[src-1] += transferBytes(it)
	}
	labels := r.rootLabels()
	return fmt.Sprintf("\n%d items will be synced, %d skipped\n%s to be synced from %s to %s\n%s to be synced from %s to %s\n", updates, skipped,
		logBytes(bytes[0]), labels[0], labels[1], logBytes(bytes[1]), labels[1], labels[0])
}

// transferBytes is Common.riLength: the content a propagated item copies, zero
// for skipped items, merges, deletions and property changes.
func transferBytes(it core.ReconItem) int64 {
	if it.Skipped() {
		return 0
	}
	src, _ := it.Sides()
	if it.Move != nil {
		return it.MoveLength()
	}
	if it.Direction == core.MergeDir || it.Action() != core.ActCopy {
		return 0
	}
	return it.Content(src).Size
}

// rootLabels names the replicas in listings and the planned-transfer summary:
// the least distinguishing path suffixes of two local roots (Fspath.differentSuffix),
// otherwise the remote host or "local".
func (r *syncRun) rootLabels() [2]string {
	labels := [2]string{r.targets[0].Abs(""), r.targets[1].Abs("")}
	if !replica.IsLocal(r.targets[0]) || !replica.IsLocal(r.targets[1]) {
		for i, target := range r.targets {
			labels[i] = "local"
			if !replica.IsLocal(target) {
				labels[i] = strings.SplitN(strings.TrimPrefix(rootLabel(target), "//"), "/", 2)[0]
			}
		}
	} else if labels[0] != "/" && labels[1] != "/" {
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
	return labels
}

// rootLabel names a replica's root in the action log; a remote root is
// named by its archive identity.
func rootLabel(t replica.Target) string {
	if !replica.IsLocal(t) {
		return replica.ArchiveRoot(t, "")
	}
	return t.Abs("")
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
	stamp := now.Format("15:04:05.00 on 02 Jan 2006")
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
	srcSide, dstSide := it.Sides()
	targets := [2]replica.Target{t1, t2}
	from, to := targets[srcSide-1], targets[dstSide-1]
	path := it.PathFor(dstSide)
	verb := "Copying "
	switch it.Action() {
	case core.ActDelete:
		short := "Deleting " + path
		return "[BGN] " + short + " from " + rootLabel(to) + "\n", "[END] " + short + "\n"
	case core.ActSetProps:
		verb = "Copying properties for "
	default:
		if it.Content(srcSide).Typ == core.File && it.Content(dstSide).Typ == core.File {
			verb = "Updating file "
		}
	}
	short := verb + path
	return "[BGN] " + short + " from " + rootLabel(from) + " to " + rootLabel(to) + "\n", "[END] " + short + "\n"
}
