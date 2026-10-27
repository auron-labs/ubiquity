package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/aaronflorey/unison-rs/internal/prefs"
)

type preferenceValue struct{ name, value string }

type filePreference struct {
	preferenceValue
	path string
	line int
}

// ExpandFiles applies source/include at their original command-line positions.
// These compatibility fragments use prefs.ml syntax; ordinary profiles use Pkl.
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
		lines, err := readPreferenceFile(stateDir, option.value, option.name == "include", false, map[string]bool{})
		if err != nil {
			return err
		}
		for _, line := range lines {
			name, _ := canonical(line.name)
			kind, exists := argKinds[name]
			if !exists || cliOnly[name] {
				return fmt.Errorf("%s, line %d: %q is not a profile preference", line.path, line.line, line.name)
			}
			value := line.value
			switch kind {
			case kBool:
				if value != "true" && value != "false" {
					return fmt.Errorf("%s, line %d: %s expects a boolean value", line.path, line.line, name)
				}
			case kInt:
				if _, err := parseInt(value); err != nil {
					return fmt.Errorf("%s, line %d: %s expects an integer value: %w", line.path, line.line, name, err)
				}
			case kTri:
				// prefs.ml's profile tri-state parser maps every other value to false.
				switch value {
				case "yes", "true":
					value = "true"
				case "default", "auto":
					value = "default"
				default:
					value = "false"
				}
			}
			values[name] = append(values[name], value)
		}
	}
	clear(p.Overrides)
	for name, values := range values {
		p.Overrides[name] = values
	}
	return nil
}

func readPreferenceFile(stateDir, name string, addExtension, optional bool, active map[string]bool) ([]filePreference, error) {
	path := filepath.Join(stateDir, name)
	if addExtension {
		if _, err := os.Stat(path); err != nil {
			path += ".prf"
		}
	}
	file, err := os.Open(path)
	if err != nil {
		if optional {
			return nil, nil
		}
		return nil, fmt.Errorf("reading preference file %s: %w", path, err)
	}
	data, readErr := io.ReadAll(file)
	closeErr := file.Close()
	if readErr != nil {
		return nil, fmt.Errorf("reading preference file %s: %w", path, readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("closing preference file %s: %w", path, closeErr)
	}
	identity, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	if active[identity] {
		return nil, fmt.Errorf("recursive preference include: %s", path)
	}
	active[identity] = true
	defer delete(active, identity)
	lines := strings.Split(strings.TrimPrefix(string(data), "\xef\xbb\xbf"), "\n")
	var reversed []filePreference
	// prefs.ml parses the reversed lines before applying their assignments.
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSuffix(lines[i], "\r")
		trimmed := strings.Trim(line, " \t\r\n")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		directive, _, _ := strings.Cut(line, " ")
		if directive == "include" || directive == "source" || directive == "include?" || directive == "source?" {
			words := preferenceWords(line)
			if len(words) != 2 {
				return nil, fmt.Errorf("%s, line %d: garbled include directive", path, i+1)
			}
			nested, err := readPreferenceFile(stateDir, words[1], strings.HasPrefix(directive, "include"), strings.HasSuffix(directive, "?"), active)
			if err != nil {
				return nil, fmt.Errorf("included from %s, line %d: %w", path, i+1, err)
			}
			for j := len(nested) - 1; j >= 0; j-- {
				reversed = append(reversed, nested[j])
			}
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("%s, line %d: garbled line (no '=')", path, i+1)
		}
		reversed = append(reversed, filePreference{preferenceValue{strings.Trim(key, " \t\r\n"), strings.Trim(value, " \t\r\n")}, path, i + 1})
	}
	for i, j := 0, len(reversed)-1; i < j; i, j = i+1, j-1 {
		reversed[i], reversed[j] = reversed[j], reversed[i]
	}
	return reversed, nil
}

func preferenceWords(line string) []string {
	var words []string
	for i := 0; i < len(line); {
		if line[i] == ' ' {
			i++
			continue
		}
		var word strings.Builder
		for i < len(line) && line[i] != ' ' {
			if line[i] == '\\' {
				i++
			}
			if i < len(line) {
				word.WriteByte(line[i])
				i++
			}
		}
		words = append(words, word.String())
	}
	return words
}
