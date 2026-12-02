package session

import (
	"maps"
	"slices"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/trace"
)

// Report actual scan/detection results, including absent archived paths. Keep
// detailed fingerprints behind the source's update+ qualifier.
func traceUpdates(logger *trace.Logger, target replica.Target, result *scan.Result) {
	if !logger.DebugEnabled("update") && !logger.DebugEnabled("update+") {
		return
	}
	paths := slices.Collect(maps.Keys(result.Snap))
	for path := range result.Updates {
		if _, scanned := result.Snap[path]; !scanned {
			paths = append(paths, path)
		}
	}
	slices.Sort(paths)
	for _, path := range paths {
		logger.Debugf("update", "scan result: %s\n", target.Abs(path))
		if change := result.Updates[path]; change != nil {
			if change.Kind == core.UIError {
				logger.Debugf("update", "  error: %s\n", change.Err)
			} else {
				logger.Debugf("update", "  detected %s update: size=%d previous=%d contentChange=%d\n", change.New.Typ, change.New.Desc.Size, change.Prev, change.New.Change)
			}
		} else {
			logger.Debugf("update", "  unchanged\n")
		}
		if info := result.Snap[path]; info != nil {
			logger.Debugf("update+", "  %s permissions=%04o size=%d mtime=%d fingerprint=%x pseudo=%t\n", info.Typ, info.Desc.Perm, info.Desc.Size, info.Desc.Mtime, info.Fp, info.Pseudo)
		}
	}
	logger.Debugf("update", "scan complete: %d paths, %d changes, %d archive refreshes\n", len(result.Snap), len(result.Updates), len(result.ArchFix))
}
