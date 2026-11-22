package prefs

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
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
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	var properties strings.Builder
	for _, name := range names {
		if name == "root" {
			name = "roots"
		}
		field, _ := profileField(name)
		value := reflect.ValueOf(profile).Field(field.Index[0])
		name = field.Tag.Get("pkl")
		fmt.Fprintf(&properties, "%s = ", name)
		switch value.Kind() {
		case reflect.Bool:
			properties.WriteString(strconv.FormatBool(value.Bool()))
		case reflect.Int:
			properties.WriteString(strconv.FormatInt(value.Int(), 10))
		case reflect.String:
			if err := writePklString(&properties, value.String()); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		case reflect.Slice:
			properties.WriteString("new Listing {\n")
			for i := range value.Len() {
				properties.WriteString("  ")
				if err := writePklString(&properties, value.Index(i).String()); err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
				properties.WriteByte('\n')
			}
			properties.WriteByte('}')
		}
		properties.WriteByte('\n')
	}

	schema, err := profileSchema(filepath.Dir(output))
	if err != nil {
		return fmt.Errorf("preparing output schema: %w", err)
	}
	content := "amends " + strconv.Quote(schema) + "\n\n" + properties.String()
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

func writePklString(out *strings.Builder, value string) error {
	if !utf8.ValidString(value) {
		return errors.New("Pkl strings require valid UTF-8")
	}
	out.WriteByte('"')
	for _, r := range value {
		switch {
		case r == '"' || r == '\\':
			out.WriteByte('\\')
			out.WriteRune(r)
		case r < 0x20 || r >= 0x7f && r <= 0x9f:
			fmt.Fprintf(out, "\\u{%x}", r)
		default:
			out.WriteRune(r)
		}
	}
	out.WriteByte('"')
	return nil
}
