package cli

import (
	"github.com/aaronflorey/unison-rs/internal/prefs"
)

type preferenceValue struct{ name, value string }

// ExpandFiles returns the overrides with source/include applied at their
// original command-line positions.
func (p *Parsed) ExpandFiles(stateDir string) (prefs.CliOverrides, error) {
	if len(p.Early["source"])+len(p.Early["include"]) == 0 {
		return p.Overrides, nil
	}
	values := prefs.CliOverrides{}
	for _, option := range p.ordered {
		if option.name != "source" && option.name != "include" {
			values[option.name] = append(values[option.name], option.value)
			continue
		}
		fragment, err := prefs.ReadPRFFragment(stateDir, option.value, option.name == "include")
		if err != nil {
			return nil, err
		}
		for name, entries := range fragment {
			values[name] = append(values[name], entries...)
		}
	}
	return values, nil
}
