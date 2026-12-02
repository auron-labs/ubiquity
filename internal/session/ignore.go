package session

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"

	"github.com/aaronflorey/unison-rs/internal/pred"
	"github.com/aaronflorey/unison-rs/internal/prefs"
)

type interactiveIgnores struct {
	mu       sync.Mutex
	patterns []string
}

func (s *Settings) ignoreSpecs() []string {
	patterns := append([]string(nil), s.Prof.Ignore...)
	if s.ignores != nil {
		s.ignores.mu.Lock()
		defer s.ignores.mu.Unlock()
		patterns = append(patterns, s.ignores.patterns...)
	}
	return patterns
}

func ignoreQuote(value string) string {
	var b strings.Builder
	b.WriteByte('{')
	for i := range len(value) {
		if strings.ContainsRune("*?[{},\\", rune(value[i])) {
			b.WriteByte('\\')
		}
		b.WriteByte(value[i])
	}
	b.WriteByte('}')
	return strings.ReplaceAll(b.String(), "->", "[-]>")
}

func ignoreRule(key, relative string) (string, string, error) {
	if key == "I" {
		return "Path " + ignoreQuote(relative), "this path", nil
	}
	if relative == "" {
		return "", "", errors.New("cannot ignore a root by its name or extension")
	}
	name := path.Base(relative)
	if key == "N" {
		return "Name " + ignoreQuote(name), "files with this name", nil
	}
	if dot := strings.LastIndexByte(name, '.'); dot >= 0 {
		return "Name {,.}*" + ignoreQuote(name[dot:]), "files with this extension", nil
	}
	return "Name " + ignoreQuote(name), "files with this extension", nil
}

func (r *syncRun) ignore(ctx context.Context, key, relative string) error {
	rule, what, err := ignoreRule(key, relative)
	if err != nil {
		return err
	}
	patterns := append(r.ignoreSpecs(), rule)
	matcher, err := pred.NewMatcher(patterns, r.Case)
	if err != nil {
		return err
	}
	r.ignores.mu.Lock()
	r.ignores.patterns = append(r.ignores.patterns, rule)
	r.ignores.mu.Unlock()
	r.Matcher = matcher
	target, err := prefs.AddIgnore(ctx, r.StateDir, r.ProfileName, r.Prof.Addprefsto, rule)
	if err != nil {
		fmt.Fprintf(r.out, "Warning: Could not write preferences file (%s: %v)\n", target, err)
		if !r.ui.Ask("Press return to continue.[<ret>] ", "\n", "", "\n") {
			return r.ui.Err()
		}
	}
	fmt.Fprintf(r.out, "  Permanently ignoring %s\n  To un-ignore, edit %s and restart Unison\n", what, prefs.ProfilePath(r.StateDir, r.ProfileName))
	return nil
}
