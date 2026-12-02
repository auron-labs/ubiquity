package core

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// Paths are root-relative, '/'-separated; the root itself is "".
// (Equivalent to Unison's Path.t / Path.local, flattened to a string.)

// Compare orders paths component-wise like Unison's Path.compare
// (children sort after their parent; components compared bytewise
// after folding under m).
func Compare(a, b string, m CaseMode) int {
	return strings.Compare(m.sortKey(a), m.sortKey(b))
}

// SortPaths sorts paths by Compare, folding each path once.
func SortPaths(paths []string, m CaseMode) {
	type keyed struct{ key, path string }
	keys := make([]keyed, len(paths))
	for i, p := range paths {
		keys[i] = keyed{m.sortKey(p), p}
	}
	slices.SortFunc(keys, func(a, b keyed) int { return strings.Compare(a.key, b.key) })
	for i, k := range keys {
		paths[i] = k.path
	}
}

// sortKey folds each component separately (an invalid UTF-8 component
// falls back to ASCII folding on its own) and joins them with NUL, which no
// path contains, so byte order equals component-wise order.
func (m CaseMode) sortKey(p string) string {
	if m == CaseSensitive {
		return strings.ReplaceAll(p, "/", "\x00")
	}
	parts := strings.Split(p, "/")
	for i := range parts {
		parts[i] = m.Fold(parts[i])
	}
	return strings.Join(parts, "\x00")
}

// Parent returns the enclosing directory path ("" for root-level names).
func Parent(p string) string {
	i := strings.LastIndexByte(p, '/')
	if i < 0 {
		return ""
	}
	return p[:i]
}

// Under reports whether p is at-or-below dir (dir="" means everywhere).
func Under(p, dir string) bool {
	return dir == "" || p == dir || strings.HasPrefix(p, dir+"/")
}

// NormalizePath accepts only root-relative paths without parent references.
// Reject before cleaning so d/../f cannot hide an invalid component.
func NormalizePath(p string) (string, error) {
	if path.IsAbs(p) || strings.ContainsRune(p, 0) {
		return "", fmt.Errorf("invalid root-relative path %q", p)
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			return "", fmt.Errorf("reference to parent directory '..' not allowed in path %q", p)
		}
	}
	p = path.Clean(p)
	if p == "." {
		p = ""
	}
	return p, nil
}

// UnderFold is Under using the configured filename comparison.
func UnderFold(p, dir string, m CaseMode) bool {
	return Under(m.Fold(p), m.Fold(dir))
}

// Transfer files and staged/retained directories are named
// TempPrefix + ... + TempSuffix.
const (
	TempPrefix = ".unison."
	TempSuffix = ".unison.tmp"
)

// IsTempName recognizes transfer files and staged/retained directories.
func IsTempName(name string) bool {
	base := path.Base(name)
	return strings.HasPrefix(base, TempPrefix) && strings.HasSuffix(base, TempSuffix)
}
