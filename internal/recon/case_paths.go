package recon

import (
	"maps"
	"strings"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/scan"
)

func nameIndex(updates map[string]*core.UpdateItem, snap map[string]*scan.Info, mode core.CaseMode) (map[string]string, map[string]bool) {
	names, collisions := map[string]string{}, map[string]bool{}
	for p := range snap {
		key := mode.Fold(p)
		if old, ok := names[key]; ok && old != p {
			collisions[key] = true
			if old < p {
				continue
			}
		}
		names[key] = p
	}
	for p := range updates {
		key := mode.Fold(p)
		if _, ok := names[key]; !ok {
			names[key] = p
		}
	}
	return names, collisions
}

// resolveName preserves existing spelling, including existing ancestors of a
// newly created path. Each replica keeps its own physical names.
func resolveName(p string, names map[string]string, mode core.CaseMode) string {
	for prefix := p; ; prefix = core.Parent(prefix) {
		if actual, ok := names[mode.Fold(prefix)]; ok {
			return actual + mode.Compose(strings.TrimPrefix(p, prefix))
		}
		if prefix == "" {
			return mode.Compose(p)
		}
	}
}

func pairCaseInsensitive(first, second map[string]*core.UpdateItem, opt *Options) (map[string]*core.UpdateItem, map[string]*core.UpdateItem, map[string]string, map[string]string) {
	names1, collisions1 := nameIndex(first, opt.Snapshot1, opt.Case)
	names2, collisions2 := nameIndex(second, opt.Snapshot2, opt.Case)
	groups := func(updates map[string]*core.UpdateItem) map[string][]string {
		g := map[string][]string{}
		for p := range updates {
			k := opt.Case.Fold(p)
			g[k] = append(g[k], p)
		}
		return g
	}
	g1, g2 := groups(first), groups(second)
	keys := maps.Clone(collisions1)
	maps.Copy(keys, collisions2)
	for k := range g1 {
		keys[k] = true
	}
	for k := range g2 {
		keys[k] = true
	}
	a, b := map[string]*core.UpdateItem{}, map[string]*core.UpdateItem{}
	paths1, paths2 := map[string]string{}, map[string]string{}
	for k := range keys {
		original := names1[k]
		if _, ok := names1[k]; !ok {
			original = names2[k]
		}
		p := resolveName(original, names1, opt.Case)
		paths1[p], paths2[p] = resolveName(p, names1, opt.Case), resolveName(p, names2, opt.Case)
		if collisions1[k] || collisions2[k] || len(g1[k]) > 1 || len(g2[k]) > 1 {
			a[p] = &core.UpdateItem{Kind: core.UIError, Err: "case-insensitive filename collision"}
			continue
		}
		if len(g1[k]) != 0 {
			a[p] = first[g1[k][0]]
		}
		if len(g2[k]) != 0 {
			b[p] = second[g2[k][0]]
		}
	}
	return a, b, paths1, paths2
}

func (o *Out) Path(side int, p string) string {
	paths := o.Paths1
	if side == 2 {
		paths = o.Paths2
	}
	if actual, ok := paths[p]; ok {
		return actual
	}
	return p
}
