package cli

import "github.com/aaronflorey/unison-rs/internal/prefs"

type preferenceValue struct{ name, value string }

// ExpandFiles applies source/include at their original command-line positions.
func (p *Parsed) ExpandFiles(stateDir string) error {
	if len(p.Early["source"])+len(p.Early["include"]) == 0 {
		return nil
	}
	values := prefs.CliOverrides{}
	for _, option := range p.ordered {
		if option.name != "source" && option.name != "include" {
			if !cliOnly[option.name] {
				values[option.name] = append(values[option.name], option.value)
			}
			continue
		}
		fragment, err := prefs.ReadPRFFragment(stateDir, option.value, option.name == "include")
		if err != nil {
			return err
		}
		for name, entries := range fragment {
			values[name] = append(values[name], entries...)
		}
	}
	clear(p.Overrides)
	for name, entries := range values {
		p.Overrides[name] = entries
	}
	return nil
}
