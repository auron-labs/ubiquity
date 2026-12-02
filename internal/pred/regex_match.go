// SPDX-License-Identifier: GPL-3.0-or-later
// Adapted from Unison src/ubase/rx.ml, Copyright 1999-2020 Benjamin C. Pierce.
// See LICENSE.upstream; upstream credits Mark William Hopkins's regexp algorithms.
package pred

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"unicode"
)

type regexExpr struct {
	kind     byte
	id       int
	set      [256]bool
	parts    []*regexExpr
	min, max int
}

var (
	regexEmpty   = &regexExpr{kind: '|', id: 0}
	regexEpsilon = &regexExpr{kind: 's', id: 1}
)

type regexKey struct {
	kind     byte
	min, max int
	parts    string
}

type regexArena struct {
	next  int
	nodes map[regexKey]*regexExpr
	sets  map[[256]bool]*regexExpr
}

func (a *regexArena) node(kind byte, parts []*regexExpr, lo, hi int) *regexExpr {
	var b strings.Builder
	for _, p := range parts {
		fmt.Fprintf(&b, "%d,", p.id)
	}
	key := regexKey{kind, lo, hi, b.String()}
	if a.nodes == nil {
		a.nodes = make(map[regexKey]*regexExpr)
	}
	if e := a.nodes[key]; e != nil {
		return e
	}
	e := &regexExpr{kind: kind, id: a.next, parts: parts, min: lo, max: hi}
	a.next++
	a.nodes[key] = e
	return e
}

func (a *regexArena) set(s [256]bool) *regexExpr {
	if a.sets == nil {
		a.sets = make(map[[256]bool]*regexExpr)
	}
	if e := a.sets[s]; e != nil {
		return e
	}
	e := &regexExpr{kind: 'c', id: a.next, set: s}
	a.next++
	a.sets[s] = e
	return e
}

func (a *regexArena) sequence(parts ...*regexExpr) *regexExpr {
	var flat []*regexExpr
	for _, p := range parts {
		if p == regexEmpty {
			return regexEmpty
		}
		if p.kind == 's' {
			flat = append(flat, p.parts...)
		} else {
			flat = append(flat, p)
		}
	}
	if len(flat) == 0 {
		return regexEpsilon
	}
	if len(flat) == 1 {
		return flat[0]
	}
	return a.node('s', flat, 0, 0)
}

func (a *regexArena) alternative(parts ...*regexExpr) *regexExpr {
	var flat []*regexExpr
	for _, p := range parts {
		if p.kind == '|' {
			flat = append(flat, p.parts...)
		} else {
			flat = append(flat, p)
		}
	}
	sort.Slice(flat, func(i, j int) bool { return flat[i].id < flat[j].id })
	unique := flat[:0]
	for _, p := range flat {
		if len(unique) == 0 || unique[len(unique)-1] != p {
			unique = append(unique, p)
		}
	}
	if len(unique) == 0 {
		return regexEmpty
	}
	if len(unique) == 1 {
		return unique[0]
	}
	return a.node('|', unique, 0, 0)
}

func (a *regexArena) repeat(e *regexExpr, lo, hi int) *regexExpr {
	if e == regexEmpty && lo > 0 {
		return regexEmpty
	}
	if e == regexEmpty || e == regexEpsilon || hi == 0 {
		return regexEpsilon
	}
	if lo == 0 && hi == 1 {
		return a.alternative(regexEpsilon, e)
	}
	if lo == 1 && hi == 1 {
		return e
	}
	return a.node('r', []*regexExpr{e}, lo, hi)
}

type regexProgram struct {
	root    *regexExpr
	arena   *regexArena
	states  map[*regexExpr]*regexDFAState
	eps     map[*regexExpr]int
	diffs   map[regexDiffKey]*regexExpr
	initial *regexDFAState
}

var regexRuntime sync.Mutex

// rx.ml:197-213 contains_epsilon memoizes in one process-global table keyed
// by the hash-consed node, ignoring pos, so the shared Bol node keeps the
// nullability of its first evaluation in any pattern for the whole process.
// After `Regex a^b` is tested, `Regex ^b` no longer matches "b"; upstream
// behaves the same way.
var regexBOL struct{ set, value bool }

type regexDFAState struct {
	expr  *regexExpr
	bol   bool
	final bool
	next  map[int]*regexDFAState
}

type regexDiffKey struct {
	expr *regexExpr
	char int
}

func (p *regexProgram) initialize() {
	if p.initial == nil {
		p.states = make(map[*regexExpr]*regexDFAState)
		p.initial = p.state(p.root, true)
	}
}

func (p *regexProgram) state(e *regexExpr, bol bool) *regexDFAState {
	// Source retains the first position flag for each cached expression.
	if state := p.states[e]; state != nil {
		return state
	}
	state := &regexDFAState{expr: e, bol: bol, final: p.nullable(e, bol) != 0, next: make(map[int]*regexDFAState)}
	p.states[e] = state
	return state
}

func (p *regexProgram) match(s string) bool {
	regexRuntime.Lock()
	defer regexRuntime.Unlock()
	p.initialize()
	state := p.initial
	for _, c := range s {
		if c > 255 {
			return false
		}
		next := state.next[int(c)]
		if next == nil {
			e := p.delta(state.expr, int(c), state.bol)
			next = p.state(e, c == '\n')
			state.next[int(c)] = next
		}
		state = next
		if state.expr == regexEmpty {
			return false
		}
	}
	return state.final
}

func (p *regexProgram) nullable(e *regexExpr, bol bool) int {
	if v, ok := p.eps[e]; ok {
		return v
	}
	result := 0
	switch e.kind {
	case '|':
		for _, child := range e.parts {
			result |= p.nullable(child, bol)
			if result == -1 {
				break
			}
		}
	case 's':
		result = -1
		for _, child := range e.parts {
			result &= p.nullable(child, bol)
			if result == 0 {
				break
			}
		}
	case 'r':
		result = -1
		if e.min != 0 {
			result = p.nullable(e.parts[0], bol)
		}
	case '^':
		if !regexBOL.set {
			regexBOL.set, regexBOL.value = true, bol
		}
		if regexBOL.value {
			result = -1
		}
	case '$':
		result = 2
	}
	if p.eps == nil {
		p.eps = make(map[*regexExpr]int)
	}
	p.eps[e] = result
	return result
}

func (p *regexProgram) delta(e *regexExpr, c int, bol bool) *regexExpr {
	key := regexDiffKey{e, c}
	if d := p.diffs[key]; d != nil {
		return d
	}
	d := regexEmpty
	switch e.kind {
	case 'c':
		if e.set[c] {
			d = regexEpsilon
		}
	case '|':
		var parts []*regexExpr
		for _, child := range e.parts {
			parts = append(parts, p.delta(child, c, bol))
		}
		d = p.arena.alternative(parts...)
	case 's':
		var parts []*regexExpr
		for i, child := range e.parts {
			remaining := append([]*regexExpr{p.delta(child, c, bol)}, e.parts[i+1:]...)
			parts = append(parts, p.arena.sequence(remaining...))
			eps := p.nullable(child, bol)
			if eps != -1 && (eps&2 != 2 || c != '\n') {
				break
			}
		}
		d = p.arena.alternative(parts...)
	case 'r':
		remaining := e
		if e.min != 0 || e.max != -1 {
			lo, hi := e.min, e.max
			if lo > 0 {
				lo--
			}
			if hi > 0 {
				hi--
			}
			remaining = p.arena.repeat(e.parts[0], lo, hi)
		}
		d = p.arena.sequence(p.delta(e.parts[0], c, bol), remaining)
	}
	if p.diffs == nil {
		p.diffs = make(map[regexDiffKey]*regexExpr)
	}
	p.diffs[key] = d
	return d
}

func (e *regexExpr) render() string {
	if e == regexEmpty {
		return classRegexp([256]bool{})
	}
	switch e.kind {
	case 'c':
		return classRegexp(e.set)
	case '^':
		return "(?m:^)"
	case '$':
		return "(?m:$)"
	case 'r':
		body := "(?:" + e.parts[0].render() + ")"
		if e.max == -1 {
			return fmt.Sprintf("%s{%d,}", body, e.min)
		}
		return fmt.Sprintf("%s{%d,%d}", body, e.min, e.max)
	default:
		parts := make([]string, len(e.parts))
		for i, p := range e.parts {
			parts[i] = p.render()
		}
		if e.kind == '|' {
			return "(?:" + strings.Join(parts, "|") + ")"
		}
		return strings.Join(parts, "")
	}
}

func (e *regexExpr) hasAnchor() bool {
	if e.kind == '^' || e.kind == '$' {
		return true
	}
	for _, p := range e.parts {
		if p.hasAnchor() {
			return true
		}
	}
	return false
}

func (p *regexProgram) foldLatin() {
	seen := make(map[*regexExpr]bool)
	var visit func(*regexExpr)
	visit = func(e *regexExpr) {
		if seen[e] {
			return
		}
		seen[e] = true
		for c, selected := range e.set {
			if !selected {
				continue
			}
			for r := unicode.SimpleFold(rune(c)); r != rune(c); r = unicode.SimpleFold(r) {
				if r <= 255 {
					e.set[r] = true
				}
			}
		}
		for _, child := range e.parts {
			visit(child)
		}
	}
	visit(p.root)
}
