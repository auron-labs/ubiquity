package replica

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// CanonicalRootPath mirrors fspath.ml:263-304 without process-global chdir.
// A directory resolves physically. A file or missing final component retains
// its basename under one existing physical parent; missing ancestors fail.
func CanonicalRootPath(input string) (string, error) {
	if input == "" {
		input = "."
	}
	root, rootErr := canonicalDirectory(input)
	if rootErr == nil {
		return root, nil
	}
	trimmed := strings.TrimRight(input, string(filepath.Separator))
	if trimmed == "" {
		return "", fmt.Errorf("cannot find canonical name of root %q: %w", input, rootErr)
	}
	parent, base := ".", trimmed
	if i := strings.LastIndexByte(trimmed, byte(filepath.Separator)); i >= 0 {
		parent, base = trimmed[:i], trimmed[i+1:]
		if parent == "" {
			parent = string(filepath.Separator)
		}
	}
	physical, err := canonicalDirectory(parent)
	if err != nil {
		return "", fmt.Errorf("cannot find canonical name of %q (%w), or its parent %q: %w", input, rootErr, parent, err)
	}
	return filepath.Join(physical, base), nil
}

func canonicalDirectory(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", &os.PathError{Op: "canonicalize", Path: path, Err: syscall.ENOTDIR}
	}
	// chdir checks search permission, not directory read permission. Use the
	// effective IDs, as the reference's kernel chdir does.
	if err := unix.Faccessat(unix.AT_FDCWD, path, unix.X_OK, unix.AT_EACCESS); err != nil {
		return "", &os.PathError{Op: "canonicalize", Path: path, Err: err}
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	if filepath.IsAbs(resolved) {
		return resolved, nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	cwd, err = filepath.EvalSymlinks(cwd)
	if err != nil {
		return "", err
	}
	return filepath.Join(cwd, resolved), nil
}
