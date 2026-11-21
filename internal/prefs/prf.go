package prefs

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/aaronflorey/unison-rs/internal/prefs/tristate"
)

// Aliases maps accepted alternate spellings to canonical pref names
// (Prefs.alias in the reference).
var Aliases = map[string]string{
	"pretendwin":         "ignoreinodenumbers",
	"numericIds":         "numericids",
	"confirmbigdeletes":  "confirmbigdel",
	"mirror":             "backup",
	"mirrornot":          "backupnot",
	"backupcurrent":      "backupcurr",
	"backupcurrentnot":   "backupcurrnot",
	"backuplocation":     "backuploc",
	"mirrorversions":     "maxbackups",
	"backupversions":     "maxbackups",
	"killServer":         "killserver",
	"showArchiveName":    "showarchive",
	"host":               "listen",
	"testServer":         "testserver",
	"moves-experimental": "movesexperimental",
	"watchBackend":       "watchbackend",
	"watchScanInterval":  "watchscaninterval",
	"clientHostName":     "clienthostname",
	"movesExperimental":  "movesexperimental",
}

type filePreference struct {
	name, value string
	path        string
	line        int
}

// ReadPRF reads the given file, resolving source and include relative to stateDir.
func ReadPRF(stateDir, path string) (CliOverrides, error) {
	lines, err := readPreferenceFile(stateDir, path, false, map[string]bool{})
	if err != nil {
		return nil, err
	}
	values := CliOverrides{}
	triType := reflect.TypeFor[tristate.TriState]()
	for _, line := range lines {
		name := line.name
		if alias, ok := Aliases[name]; ok {
			name = alias
		}
		fieldName := name
		if name == "root" {
			fieldName = "roots"
		}
		field, ok := profileField(fieldName)
		tag := field.Tag.Get("pkl")
		cliName := strings.ToLower(tag)
		if tag == "fastercheckUNSAFE" {
			cliName = tag
		}
		if !ok || fieldName != cliName || name == "roots" || tag == "interactiveIgnore" {
			return nil, fmt.Errorf("%s, line %d: %q is not a profile preference", line.path, line.line, line.name)
		}
		value := line.value
		switch {
		case field.Type.Kind() == reflect.Bool || name == "dumbtty":
			if value != "true" && value != "false" {
				return nil, fmt.Errorf("%s, line %d: %s expects a boolean value", line.path, line.line, name)
			}
		case field.Type.Kind() == reflect.Int:
			if _, err := ParseInteger(value); err != nil {
				return nil, fmt.Errorf("%s, line %d: %s expects an integer value: %w", line.path, line.line, name, err)
			}
		case field.Type == triType:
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
	return values, nil
}

// ReadPRFFragment resolves a command-line source/include file in the state directory.
func ReadPRFFragment(stateDir, name string, include bool) (CliOverrides, error) {
	return ReadPRF(stateDir, preferenceFilePath(stateDir, name, include))
}

func preferenceFilePath(stateDir, name string, addExtension bool) string {
	path := filepath.Join(stateDir, name)
	if addExtension {
		if _, err := os.Stat(path); err != nil {
			path += ".prf"
		}
	}
	return path
}

func readPreferenceFile(stateDir, path string, optional bool, active map[string]bool) ([]filePreference, error) {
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
		directive, _, hasArgument := strings.Cut(line, " ")
		if hasArgument && (directive == "include" || directive == "source" || directive == "include?" || directive == "source?") {
			words := preferenceWords(line)
			if len(words) != 2 {
				return nil, fmt.Errorf("%s, line %d: garbled include directive", path, i+1)
			}
			nestedPath := preferenceFilePath(stateDir, words[1], strings.HasPrefix(directive, "include"))
			nested, err := readPreferenceFile(stateDir, nestedPath, strings.HasSuffix(directive, "?"), active)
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
		reversed = append(reversed, filePreference{strings.Trim(key, " \t\r\n"), strings.Trim(value, " \t\r\n"), path, i + 1})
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
