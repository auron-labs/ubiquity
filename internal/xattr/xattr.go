// Package xattr implements the Linux extended-attribute part of Props.Xattr.
package xattr

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/pred"
	"golang.org/x/sys/unix"
)

// Specs travels with an approved snapshot so later checks use the same filter.
type Specs struct {
	Enabled    bool     `json:"enabled,omitempty"`
	Ignore     []string `json:"ignore,omitempty"`
	IgnoreNot  []string `json:"ignoreNot,omitempty"`
	IgnoreCase bool     `json:"ignoreCase,omitempty"`
	Latin1     bool     `json:"latin1,omitempty"`
}

type Options struct {
	Specs
	ignore, not *pred.Matcher
}

func Compile(s Specs) (Options, error) {
	// Pred.create's initial patterns remain active when profiles add rules.
	ignore := []string{"Regex !(security|trusted)[.].*", "Path !system.posix_acl_*"}
	for _, pattern := range s.Ignore {
		if !slices.Contains(ignore, pattern) {
			ignore = append(ignore, pattern)
		}
	}
	s.Ignore = ignore
	o := Options{Specs: s}
	var err error
	if o.ignore, err = pred.NewMatcher(s.Ignore, core.NewCaseMode(s.IgnoreCase, !s.Latin1)); err != nil {
		return o, err
	}
	if o.not, err = pred.NewMatcher(s.IgnoreNot, core.NewCaseMode(s.IgnoreCase, !s.Latin1)); err != nil {
		return o, err
	}
	return o, nil
}

// These conversions deliberately follow props_xattr.c, including its treatment
// of a literal leading '!' inside the user namespace.
func exposedName(name string) string {
	if after, ok := strings.CutPrefix(name, "user."); ok {
		return after
	}
	return "!" + name
}

func syscallName(name string) string {
	if after, ok := strings.CutPrefix(name, "!"); ok {
		return after
	}
	return "user." + name
}

func (o Options) selected(name string) bool {
	return !o.ignore.Test(name) || o.not.Test(name)
}

// JSON byte slices preserve both raw attribute-name bytes and binary values.
// A sorted list gives Props a comparable, deterministic representation.
type attribute struct {
	Name  []byte `json:"Name"`
	Value []byte `json:"Value"`
}

func unsupported(err error) bool { return errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.ENOSYS) }

func Read(path string, o Options) (string, error) {
	if !o.Enabled {
		return "", nil
	}
	var names []byte
	for {
		n, err := unix.Listxattr(path, nil)
		if unsupported(err) {
			return "", nil
		}
		if err != nil {
			return "", fmt.Errorf("listxattr %s: %w", path, err)
		}
		names = make([]byte, n)
		n, err = unix.Listxattr(path, names)
		if errors.Is(err, unix.ERANGE) {
			continue
		}
		if err == nil && n > len(names) {
			continue
		}
		if unsupported(err) {
			return "", nil
		}
		if err != nil {
			return "", fmt.Errorf("listxattr %s: %w", path, err)
		}
		names = names[:n]
		break
	}
	attrs := []attribute{}
	for raw := range bytes.SplitSeq(names, []byte{0}) {
		if len(raw) == 0 {
			continue
		}
		name := exposedName(string(raw))
		if !o.selected(name) {
			continue
		}
		var value []byte
		for {
			n, err := unix.Getxattr(path, syscallName(name), nil)
			if unsupported(err) {
				return "", nil
			}
			if err != nil {
				return "", fmt.Errorf("getxattr %s (%q): %w", path, name, err)
			}
			if n > 16777211 {
				return "", fmt.Errorf("extended attribute %q is larger than 16 MB", name)
			}
			value = make([]byte, n)
			n, err = unix.Getxattr(path, syscallName(name), value)
			if unsupported(err) {
				return "", nil
			}
			if errors.Is(err, unix.ERANGE) {
				continue
			}
			if err == nil && n > len(value) {
				continue
			}
			if err != nil {
				return "", fmt.Errorf("getxattr %s (%q): %w", path, name, err)
			}
			value = value[:n]
			break
		}
		attrs = append(attrs, attribute{Name: []byte(name), Value: value})
	}
	sort.Slice(attrs, func(i, j int) bool { return bytes.Compare(attrs[i].Name, attrs[j].Name) < 0 })
	b, err := json.Marshal(attrs)
	return string(b), err
}

func Apply(path, encoded string, o Options) error {
	if !o.Enabled || encoded == "" {
		return nil
	}
	var wanted []attribute
	if err := json.Unmarshal([]byte(encoded), &wanted); err != nil {
		return fmt.Errorf("invalid archived xattrs: %w", err)
	}
	before, err := Read(path, o)
	if err != nil {
		return err
	}
	if before == "" {
		return fmt.Errorf("extended attributes are not supported on %s", path)
	}
	var current []attribute
	if err := json.Unmarshal([]byte(before), &current); err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, a := range wanted {
		name := string(a.Name)
		if !o.selected(name) {
			continue
		}
		keep[name] = true
		found := false
		for _, b := range current {
			if bytes.Equal(a.Name, b.Name) && bytes.Equal(a.Value, b.Value) {
				found = true
				break
			}
		}
		if !found {
			if err := unix.Setxattr(path, syscallName(name), a.Value, 0); err != nil {
				return fmt.Errorf("setxattr %s (%q): %w", path, name, err)
			}
		}
	}
	for _, a := range current {
		if !keep[string(a.Name)] {
			if err := unix.Removexattr(path, syscallName(string(a.Name))); err != nil {
				return fmt.Errorf("removexattr %s (%q): %w", path, a.Name, err)
			}
		}
	}
	after, err := Read(path, o)
	if err != nil {
		return err
	}
	// Re-encode only selected attributes when an archived filter has changed.
	selected := []attribute{}
	for _, a := range wanted {
		if o.selected(string(a.Name)) {
			selected = append(selected, a)
		}
	}
	b, err := json.Marshal(selected)
	if err != nil {
		return err
	}
	if after != string(b) {
		return fmt.Errorf("failed to set requested extended attributes on %s", path)
	}
	return nil
}
