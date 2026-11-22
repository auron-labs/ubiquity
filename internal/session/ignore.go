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

func (in *textInput) ignore(ctx context.Context, s *Settings, key, relative string) error {
	rule, what, err := ignoreRule(key, relative)
	if err != nil {
		return err
	}
	patterns := append(s.ignoreSpecs(), rule)
	matcher, err := pred.NewMatcher(patterns, s.IgnoreCase, s.Latin1)
	if err != nil {
		return err
	}
	if s.ignores == nil {
		s.ignores = &interactiveIgnores{}
	}
	s.ignores.mu.Lock()
	s.ignores.patterns = append(s.ignores.patterns, rule)
	s.ignores.mu.Unlock()
	s.Matcher = matcher
	target, err := prefs.AddIgnore(ctx, s.StateDir, s.ProfileName, s.Prof.Addprefsto, rule)
	if err != nil {
		fmt.Fprintf(in.out, "Warning: Could not write preferences file (%s: %v)\n", target, err)
		if !in.ask("Press return to continue.[<ret>] ", "\n", "", "\n") {
			return in.err
		}
	}
	fmt.Fprintf(in.out, "  Permanently ignoring %s\n  To un-ignore, edit %s and restart Unison\n", what, prefs.ProfilePath(s.StateDir, s.ProfileName))
	return nil
}
