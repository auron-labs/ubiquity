package session

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/state"
)

// ArchiveNames are the connected roots' archive identities (host-qualified
// roots after `rootalias` rewriting).
func ArchiveNames(s *Settings, t1, t2 replica.Target) ([2]string, error) {
	var names [2]string
	aliases := map[string]string{}
	for _, rule := range s.Prof.Rootalias {
		parts := strings.Split(rule, " -> ")
		if len(parts) != 2 {
			return names, fmt.Errorf("rootalias %s should be two strings separated by ' -> '", rule)
		}
		from, to := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
		aliases[from] = to
	}
	for i, target := range []replica.Target{t1, t2} {
		name := replica.ArchiveRoot(target, s.Prof.ClientHostName)
		if alias, exists := aliases[name]; exists {
			name = alias
		}
		names[i] = name
	}
	return names, nil
}

func showArchiveNames(out io.Writer, names [2]string) {
	for _, name := range names {
		full, hash := archiveNameRecord(name, names)
		fmt.Fprintf(out, "Archive name is %s; hashcode is %s\n", full, hash)
	}
}

func archiveNameRecord(name string, names [2]string) (string, string) {
	sort.Strings(names[:])
	full := name + ";" + strings.Join(names[:], ", ") + ";23"
	return full, fmt.Sprintf("%x", md5.Sum([]byte(full)))
}

func sameRoots(a, b, x, y string) bool { return a == x && b == y || a == y && b == x }

// legacyRootCandidates retains the current connection address while replacing
// its path with an explicitly aliased archive path. Legacy databases used
// canonical local paths / SSH URIs, before host-qualified archive identities.
func legacyRootCandidates(root replica.Root, name string) []string {
	var roots []string
	// A home-relative SSH root has no legacy name of its own: its spelling
	// used to mean an absolute path, so matching it would bind the history
	// of another directory.
	if filepath.IsAbs(root.Path) {
		roots = []string{root.LegacyArchiveRoot(root.Path)}
	}
	if !strings.HasPrefix(name, "//") {
		return roots
	}
	_, oldPath, ok := strings.Cut(name[2:], "/")
	if !ok || !filepath.IsAbs(oldPath) {
		return roots
	}
	if oldRoot := root.LegacyArchiveRoot(oldPath); !slices.Contains(roots, oldRoot) {
		// Explicit identities determine replica orientation when old and
		// current path pairs overlap (for example, crossed root aliases).
		roots = append([]string{oldRoot}, roots...)
	}
	return roots
}

func orderedArchivePath(stateDir, r1, r2 string) string {
	h := sha256.Sum256([]byte(r1 + "\x00" + r2))
	return filepath.Join(stateDir, "db", "ar"+hex.EncodeToString(h[:8])+".db")
}

// LocateArchive returns the archive path for the named roots and the root
// pair its history was recorded under. A legacy archive (named by canonical
// roots in either order) is linked from the current name; two distinct
// archives for the same roots are an error.
func LocateArchive(s *Settings, names [2]string) (string, [2]string, error) {
	current := [2]string{s.Root1, s.Root2}
	x, y := names[0], names[1]
	if y < x {
		x, y = y, x
	}
	canonical := orderedArchivePath(s.StateDir, x, y)
	paths := []string{canonical}
	seen := map[string]bool{canonical: true}
	var pairs [][2]string
	for _, a := range legacyRootCandidates(s.R1, names[0]) {
		for _, b := range legacyRootCandidates(s.R2, names[1]) {
			pairs = append(pairs, [2]string{a, b})
			for _, pair := range [][2]string{{a, b}, {b, a}} {
				path := orderedArchivePath(s.StateDir, pair[0], pair[1])
				if !seen[path] {
					paths, seen[path] = append(paths, path), true
				}
			}
		}
	}
	var selected string
	var selectedInfo os.FileInfo
	legacy := current
	for i, path := range paths {
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return "", current, err
		}
		info, err := os.Stat(path)
		if err != nil {
			return "", current, err
		}
		a, b, err := state.ReadRoots(path)
		if err != nil {
			return "", current, err
		}
		candidate := current
		matches := sameRoots(a, b, names[0], names[1]) || a == "" && b == ""
		for _, pair := range pairs {
			if sameRoots(a, b, pair[0], pair[1]) {
				matches, candidate = true, pair
				break
			}
		}
		if !matches {
			if i == 0 {
				return "", current, fmt.Errorf("archive belongs to different roots: %q and %q", a, b)
			}
			continue
		}
		if selectedInfo != nil && !os.SameFile(selectedInfo, info) {
			return "", current, fmt.Errorf("two archives exist for this root pair: %s and %s; refusing to choose synchronization history; preserve both and resolve the duplicate archives before retrying", selected, path)
		}
		selected, selectedInfo = path, info
		legacy = candidate
	}
	if err := os.MkdirAll(filepath.Dir(canonical), 0o755); err != nil {
		return "", current, err
	}
	if selected != "" && selected != canonical {
		if err := os.Symlink(filepath.Base(selected), canonical); err != nil {
			info, statErr := os.Stat(canonical)
			if !os.IsExist(err) || statErr != nil || !os.SameFile(selectedInfo, info) {
				return "", current, fmt.Errorf("linking legacy archive: %w", err)
			}
		}
	}
	return canonical, legacy, nil
}
