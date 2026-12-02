package prefs

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/apple/pkl-go/pkl"
)

// ConvertPRF expands the legacy profile and writes a native Pkl amendment.
// Relative source/include directives are resolved from the input directory.
func ConvertPRF(ctx context.Context, input, output string) error {
	values, err := ReadPRF(filepath.Dir(input), input)
	if err != nil {
		return err
	}
	profile := DefaultProfile()
	if err := ApplyCLI(&profile, values); err != nil {
		return err
	}

	// Emit only assigned preferences so the native schema still supplies defaults.
	// Use the effective listing for assigned lists that already have default entries.
	var properties strings.Builder
	for _, name := range slices.Sorted(maps.Keys(values)) {
		if slices.ContainsFunc(values[name], func(v string) bool { return !utf8.ValidString(v) }) {
			return fmt.Errorf("%s: Pkl strings require valid UTF-8", name)
		}
		pref, _ := Lookup(name)
		value := reflect.ValueOf(profile).Field(pref.field.Index[0])
		fmt.Fprintf(&properties, "%s = ", pref.field.Tag.Get("pkl"))
		switch value.Kind() {
		case reflect.Bool:
			properties.WriteString(strconv.FormatBool(value.Bool()))
		case reflect.Int:
			properties.WriteString(strconv.FormatInt(value.Int(), 10))
		case reflect.String:
			properties.WriteString(pklString(value.String()))
		case reflect.Slice:
			properties.WriteString("new Listing {\n")
			for i := range value.Len() {
				properties.WriteString("  " + pklString(value.Index(i).String()) + "\n")
			}
			properties.WriteByte('}')
		}
		properties.WriteByte('\n')
	}

	schema, err := profileSchema(filepath.Dir(output))
	if err != nil {
		return fmt.Errorf("preparing output schema: %w", err)
	}
	content := "amends " + pklString(schema) + "\n\n" + properties.String()
	evaluator, err := pkl.NewEvaluator(ctx, pkl.PreconfiguredOptions, profileEvaluatorOptions)
	if err != nil {
		return fmt.Errorf("pkl evaluator: %w", err)
	}
	defer evaluator.Close()
	source := pkl.FileSource(output)
	source.Contents = content
	if _, err := Load(ctx, evaluator, source); err != nil {
		return fmt.Errorf("validating converted profile: %w", err)
	}
	if err := createProfileFile(output, []byte(content)); err != nil {
		return fmt.Errorf("writing converted profile: %w", err)
	}
	return nil
}

// pklString returns s, which must be valid UTF-8, as a Pkl string literal.
func pklString(s string) string {
	var out strings.Builder
	out.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			out.WriteByte('\\')
			out.WriteRune(r)
		case !strconv.IsPrint(r):
			fmt.Fprintf(&out, "\\u{%x}", r)
		default:
			out.WriteRune(r)
		}
	}
	out.WriteByte('"')
	return out.String()
}
