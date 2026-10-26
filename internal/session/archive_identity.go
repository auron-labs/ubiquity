package session

import (
	"crypto/md5"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/state"
)

func archiveIdentities(s *Settings, targets ...replica.Target) ([2]string, error) {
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
	for i, target := range targets {
		name := replica.ArchiveRoot(target, s.Prof.ClientHostName)
		if alias, exists := aliases[name]; exists {
			name = alias
		}
		names[i] = name
	}
	return names, nil
}

func showArchiveNames(out io.Writer, names [2]string) {
	ordered := []string{names[0], names[1]}
	sort.Strings(ordered)
	for _, name := range names {
		full := name + ";" + strings.Join(ordered, ", ") + ";23"
		fmt.Fprintf(out, "Archive name is %s; hashcode is %x\n", full, md5.Sum([]byte(full)))
	}
}

func sameRoots(a, b, x, y string) bool { return a == x && b == y || a == y && b == x }

func identityArchivePath(s *Settings, names [2]string) (string, error) {
	x, y := names[0], names[1]
	if y < x {
		x, y = y, x
	}
	canonical := orderedArchivePath(s.StateDir, x, y)
	paths := []string{canonical, orderedArchivePath(s.StateDir, s.Root1, s.Root2), orderedArchivePath(s.StateDir, s.Root2, s.Root1)}
	var selected string
	var selectedInfo os.FileInfo
	for i, path := range paths {
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return "", err
		}
		info, err := os.Stat(path)
		if err != nil {
			return "", err
		}
		a, b, err := state.ReadRoots(path)
		if err != nil {
			return "", err
		}
		matches := sameRoots(a, b, names[0], names[1]) || sameRoots(a, b, s.Root1, s.Root2) || a == "" && b == ""
		if !matches {
			if i == 0 {
				return "", fmt.Errorf("archive belongs to different roots: %q and %q", a, b)
			}
			continue
		}
		if selectedInfo != nil && !os.SameFile(selectedInfo, info) {
			return "", fmt.Errorf("two archives exist for this root pair: %s and %s; refusing to choose synchronization history; preserve both and resolve the duplicate archives before retrying", selected, path)
		}
		selected, selectedInfo = path, info
	}
	if err := os.MkdirAll(filepath.Dir(canonical), 0o755); err != nil {
		return "", err
	}
	if selected != "" && selected != canonical {
		if err := os.Symlink(filepath.Base(selected), canonical); err != nil {
			info, statErr := os.Stat(canonical)
			if !os.IsExist(err) || statErr != nil || !os.SameFile(selectedInfo, info) {
				return "", fmt.Errorf("linking legacy archive: %w", err)
			}
		}
	}
	return canonical, nil
}
