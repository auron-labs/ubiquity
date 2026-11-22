// SPDX-License-Identifier: GPL-3.0-or-later
// Adapted from Unison src/ubase/rx.ml, Copyright 1999-2020 Benjamin C. Pierce.
// See LICENSE.upstream; upstream credits Mark William Hopkins's regexp algorithms.
package pred

import (
	"errors"
	"fmt"
	"strings"
)

// Source rx.ml parses bytes; s already has ByteString's one-rune-per-byte form.
func parseRegex(s string) (*regexProgram, error) {
	p := regexParser{chars: []rune(s), arena: regexArena{next: 2}}
	r, err := p.expression()
	if err != nil || p.pos != len(p.chars) {
		return nil, fmt.Errorf("malformed regular expression %q", s)
	}
	return &regexProgram{root: r, arena: &p.arena}, nil
}

type regexParser struct {
	chars []rune
	pos   int
	arena regexArena
}

func (p *regexParser) accept(c rune) bool {
	if p.pos < len(p.chars) && p.chars[p.pos] == c {
		p.pos++
		return true
	}
	return false
}

func (p *regexParser) expression() (*regexExpr, error) {
	left, err := p.branch()
	if err != nil {
		return nil, err
	}
	for p.accept('|') {
		right, err := p.branch()
		if err != nil {
			return nil, err
		}
		left = p.arena.alternative(left, right)
	}
	return left, nil
}

func (p *regexParser) branch() (*regexExpr, error) {
	first, err := p.piece()
	if err != nil {
		return nil, err
	}
	parts := []*regexExpr{first}
	for p.pos < len(p.chars) && p.chars[p.pos] != '|' && p.chars[p.pos] != ')' {
		r, err := p.piece()
		if err != nil {
			return nil, err
		}
		parts = append(parts, r)
	}
	return p.arena.sequence(parts...), nil
}

func (p *regexParser) piece() (*regexExpr, error) {
	r, err := p.atom()
	if err != nil {
		return nil, err
	}
	if p.accept('*') {
		return p.arena.repeat(r, 0, -1), nil
	}
	if p.accept('+') {
		return p.arena.repeat(r, 1, -1), nil
	}
	if p.accept('?') {
		return p.arena.repeat(r, 0, 1), nil
	}
	if !p.accept('{') {
		return r, nil
	}
	minimum, found, err := p.integer()
	if err != nil || !found {
		return nil, errors.New("invalid repetition")
	}
	maximum := minimum
	if p.accept(',') {
		maximum, found, err = p.integer()
		if err != nil {
			return nil, err
		}
		if !found {
			maximum = -1
		}
	}
	if !p.accept('}') || maximum != -1 && maximum < minimum {
		return nil, errors.New("invalid repetition")
	}
	return p.arena.repeat(r, minimum, maximum), nil
}

func (p *regexParser) atom() (*regexExpr, error) {
	if p.pos == len(p.chars) {
		return nil, errors.New("missing regular expression atom")
	}
	c := p.chars[p.pos]
	p.pos++
	switch c {
	case '.':
		var set [256]bool
		for c := range set {
			set[c] = true
		}
		return p.arena.set(set), nil
	case '^', '$':
		return p.arena.node(byte(c), nil, 0, 0), nil
	case '(':
		r, err := p.expression()
		if err != nil || !p.accept(')') {
			return nil, errors.New("unclosed regular expression group")
		}
		return r, nil
	case '[':
		return p.class()
	case '\\':
		if p.pos == len(p.chars) || !strings.ContainsRune(`|()*+?[.^${\`, p.chars[p.pos]) {
			return nil, errors.New("invalid regular expression escape")
		}
		c = p.chars[p.pos]
		p.pos++
	case '*', '+', '?', '{':
		return nil, errors.New("unexpected regular expression quantifier")
	}
	if c > 255 {
		return nil, errors.New("non-byte regular expression atom")
	}
	var set [256]bool
	set[c] = true
	return p.arena.set(set), nil
}

func (p *regexParser) integer() (int, bool, error) {
	n, found := 0, false
	for p.pos < len(p.chars) && p.chars[p.pos] >= '0' && p.chars[p.pos] <= '9' {
		digit := int(p.chars[p.pos] - '0')
		// Source checks overflow after OCaml's one-bit-shorter integer wrap.
		next := ((n*10 + digit) << 1) >> 1
		if next < n {
			return 0, false, errors.New("repetition count overflow")
		}
		n, found = next, true
		p.pos++
	}
	return n, found, nil
}

func (p *regexParser) class() (*regexExpr, error) {
	negate := p.accept('^')
	var set [256]bool
	started := false
	for !started || !p.accept(']') {
		a, err := p.classChar()
		if err != nil {
			return nil, err
		}
		started = true
		if p.accept('-') {
			if p.accept(']') {
				set[a], set['-'] = true, true
				break
			}
			b, err := p.classChar()
			if err != nil {
				return nil, err
			}
			if b < a {
				a, b = b, a
			}
			for c := a; c <= b; c++ {
				set[c] = true
			}
		} else {
			set[a] = true
		}
	}
	if negate {
		for c := range set {
			set[c] = !set[c]
		}
	}
	return p.arena.set(set), nil
}

func (p *regexParser) classChar() (int, error) {
	if p.pos == len(p.chars) {
		return 0, errors.New("unclosed regular expression class")
	}
	c := p.chars[p.pos]
	p.pos++
	if c == '[' {
		if p.accept('=') || p.accept(':') {
			return 0, errors.New("unsupported regular expression class")
		}
		if p.accept('.') {
			if p.pos == len(p.chars) {
				return 0, errors.New("unclosed collating element")
			}
			c = p.chars[p.pos]
			p.pos++
			if !p.accept('.') || !p.accept(']') {
				return 0, errors.New("invalid collating element")
			}
		}
	}
	if c > 255 {
		return 0, errors.New("non-byte regular expression class")
	}
	return int(c), nil
}
