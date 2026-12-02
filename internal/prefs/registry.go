package prefs

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/aaronflorey/unison-rs/internal/prefs/tristate"
)

// Kind is how a preference value is written on the command line and in .prf files.
type Kind int

const (
	KindBool Kind = iota
	KindTriState
	KindInt
	KindString
	KindList
)

// Preference is a schema property under its Unison preference name.
type Preference struct {
	Name  string
	Kind  Kind
	field reflect.StructField
}

var triStateType = reflect.TypeFor[tristate.TriState]()

// Preferences lists the schema properties settable from the command line and
// .prf files, in schema order.
var Preferences = func() []Preference {
	var preferences []Preference
	for field := range reflect.TypeFor[Profile]().Fields() {
		tag := field.Tag.Get("pkl")
		name := strings.ToLower(tag)
		switch tag {
		case "interactiveIgnore":
			continue
		case "roots":
			name = "root"
		case "fastercheckUNSAFE":
			name = tag
		}
		kind := KindString
		switch {
		case tag == "dumbtty":
			// Upstream dumbtty is a plain boolean; only Pkl has the "default" sentinel.
			kind = KindBool
		case field.Type == triStateType:
			kind = KindTriState
		case field.Type.Kind() == reflect.Bool:
			kind = KindBool
		case field.Type.Kind() == reflect.Int:
			kind = KindInt
		case field.Type.Kind() == reflect.Slice:
			kind = KindList
		}
		preferences = append(preferences, Preference{name, kind, field})
	}
	return preferences
}()

var preferencesByName = func() map[string]Preference {
	m := make(map[string]Preference, len(Preferences))
	for _, pref := range Preferences {
		m[pref.Name] = pref
	}
	return m
}()

// Lookup returns the schema preference with the given canonical name.
func Lookup(name string) (Preference, bool) {
	pref, ok := preferencesByName[name]
	return pref, ok
}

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

// ParseBool accepts OCaml's bool_of_string literals, as Uarg.Bool and
// Prefs.string2bool do.
func ParseBool(s string) (bool, error) {
	switch s {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, fmt.Errorf("%q is not a boolean", s)
}

// Expected names the literal a preference of kind needs when value is not
// one ("a boolean" or "an integer", as uarg.ml words it); "" when it is.
func Expected(kind Kind, value string) string {
	switch kind {
	case KindBool:
		if _, err := ParseBool(value); err != nil {
			return "a boolean"
		}
	case KindInt:
		if _, err := ParseInteger(value); err != nil {
			return "an integer"
		}
	}
	return ""
}

// normalizeTriState maps a value like Prefs.createBoolWithDefault (prefs.ml):
// anything other than yes/true/default/auto is false.
func normalizeTriState(s string) string {
	switch s {
	case "yes", "true":
		return string(tristate.True)
	case "default", "auto":
		return string(tristate.Default)
	}
	return string(tristate.False)
}
