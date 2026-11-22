package recon

import (
	"strings"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/scan"
)

func nameIndex(updates map[string]*core.UpdateItem, snap map[string]*scan.Info, latin1 bool) (map[string]string, map[string]bool) {
	names, collisions := map[string]string{}, map[string]bool{}
	for p := range snap {
		key := core.FoldCase(p, latin1)
		if old, ok := names[key]; ok && old != p {
			collisions[key] = true
			if old < p {
				continue
			}
		}
		names[key] = p
	}
	for p := range updates {
		key := core.FoldCase(p, latin1)
		if _, ok := names[key]; !ok {
			names[key] = p
		}
	}
	return names, collisions
}

// resolveName preserves existing spelling, including existing ancestors of a
// newly created path. Each replica keeps its own physical names.
func resolveName(p string, names map[string]string, latin1 bool) string {
	for prefix := p; ; prefix = core.Parent(prefix) {
		if actual, ok := names[core.FoldCase(prefix, latin1)]; ok {
			suffix := strings.TrimPrefix(p, prefix)
			if !latin1 {
				suffix = core.ComposePath(suffix)
			}
			return actual + suffix
		}
		if prefix == "" {
			if !latin1 {
				return core.ComposePath(p)
			}
			return p
		}
	}
}

func pairCaseInsensitive(first, second map[string]*core.UpdateItem, opt *Options) (map[string]*core.UpdateItem, map[string]*core.UpdateItem, map[string]string, map[string]string) {
	names1, collisions1 := nameIndex(first, opt.Snapshot1, opt.Latin1)
	names2, collisions2 := nameIndex(second, opt.Snapshot2, opt.Latin1)
	groups := func(updates map[string]*core.UpdateItem) map[string][]string {
		g := map[string][]string{}
		for p := range updates {
			k := core.FoldCase(p, opt.Latin1)
			g[k] = append(g[k], p)
		}
		return g
	}
	g1, g2 := groups(first), groups(second)
	keys := map[string]bool{}
	for k := range g1 {
		keys[k] = true
	}
	for k := range g2 {
		keys[k] = true
	}
	for k := range collisions1 {
		keys[k] = true
	}
	for k := range collisions2 {
		keys[k] = true
	}
	a, b := map[string]*core.UpdateItem{}, map[string]*core.UpdateItem{}
	paths1, paths2 := map[string]string{}, map[string]string{}
	for k := range keys {
		original := names1[k]
		if _, ok := names1[k]; !ok {
			original = names2[k]
		}
		p := resolveName(original, names1, opt.Latin1)
		paths1[p], paths2[p] = resolveName(p, names1, opt.Latin1), resolveName(p, names2, opt.Latin1)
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
