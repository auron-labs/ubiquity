package core

import (
	"fmt"
	"path"
	"strings"
)

// Paths are root-relative, '/'-separated; the root itself is "".
// (Equivalent to Unison's Path.t / Path.local, flattened to a string.)

// Compare orders paths component-wise like Unison's Path.compare
// (children sort after their parent; components compared bytewise,
// or case-folded when ignorecase is in effect).
func Compare(a, b string, ignoreCase bool, latin1 ...bool) int {
	latin := len(latin1) > 0 && latin1[0]
	as, bs := strings.Split(a, "/"), strings.Split(b, "/")
	for i := 0; i < len(as) && i < len(bs); i++ {
		x, y := as[i], bs[i]
		if ignoreCase {
			x, y = FoldCase(x, latin), FoldCase(y, latin)
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(as) < len(bs):
		return -1
	case len(as) > len(bs):
		return 1
	default:
		return 0
	}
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
func UnderFold(p, dir string, fold bool, latin1 ...bool) bool {
	if fold {
		latin := len(latin1) > 0 && latin1[0]
		p, dir = FoldCase(p, latin), FoldCase(dir, latin)
	}
	return Under(p, dir)
}

// IsTempName recognizes transfer files and staged/retained directories.
func IsTempName(name string) bool {
	base := path.Base(name)
	return strings.HasPrefix(base, ".unison.") && strings.HasSuffix(base, ".unison.tmp")
}
