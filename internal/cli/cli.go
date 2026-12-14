// Package cli parses Unison-compatible command lines.
//
// Every preference name is an option `-name`; bools take no argument
// (-auto) or an attached value (-auto=false); other options take
// `-name value` or `-name=value`; list prefs repeat. Positional args
// are `[profile]` or `[root1 root2]` or `[profile root1 root2]`
// (uicommon.ml). Unknown options and malformed values exit 2
// (uarg.ml/prefs.ml).
package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/aaronflorey/unison-rs/internal/prefs"
)

type option struct {
	name string
	kind prefs.Kind
	help string
}

// cliOptions are the options outside the profile schema; their values go to
// Parsed.Early. Options without help text are accepted but not listed.
var cliOptions = []option{
	{"version", prefs.KindBool, "Print the application version and exit."},
	{"doc", prefs.KindString, "Print a manual topic (topics, all, preferences)."},
	{"ui", prefs.KindString, "Select text UI; graphical UI is unavailable."},
	{"server", prefs.KindBool, "Serve the Go protocol on standard input/output."},
	{"socket", prefs.KindString, "Unavailable: use SSH roots."},
	{"listen", prefs.KindList, "Listener address for socket mode; inactive without socket mode."},
	{"selftest", prefs.KindBool, "Run native internal tests; clears roots and backups whose names contain 'test'."},
	{"testserver", prefs.KindBool, "Connect and validate preferences, then exit without scanning or syncing."},
	{"i", prefs.KindBool, "Choose a native profile interactively."},
	{"dumparchives", prefs.KindBool, "Export loaded native history to private per-root dump files before scanning."},
	{"prefsman", prefs.KindString, "Emit native mdoc preference documentation (short or full)."},
	{"prefsdocs", prefs.KindBool, "Emit native TeX preference documentation on stderr and exit."},
	{"source", prefs.KindString, "Apply a Source-style preference fragment from the state directory."},
	{"include", prefs.KindString, "Apply a Source-style fragment, trying the filename then its .prf suffix."},
	{"help", prefs.KindBool, "Print options and exit 2."},
	{"expert", prefs.KindBool, ""},
	{"showprev", prefs.KindBool, ""},
}

// Removed preferences get a specific refusal rather than "unknown option" (C-CLI-8).
var removed = map[string]string{
	"rshcmd":       "the rshcmd preference is no longer supported (use sshcmd)",
	"rshargs":      "the rshargs preference is no longer supported (use sshargs)",
	"copyquoterem": "the copyquoterem preference is no longer supported",
	"sshversion":   "the sshversion preference is no longer supported",
}

// ArgError is a command-line usage error (exit 2).
type ArgError struct{ Msg string }

func (e *ArgError) Error() string { return e.Msg }

// ErrHelpRequested stops parsing at Source's special -help option.
var ErrHelpRequested = errors.New("help requested")

type Parsed struct {
	Overrides   prefs.CliOverrides  // canonical pref name -> values
	Positionals []string            // anonymous args (roots or profile)
	Early       map[string][]string // cliOptions values
	ordered     []preferenceValue   // Overrides plus source/include, in argument order
}

// aliasOnly lists canonical preferences whose upstream spelling differs from
// their lowercase name: the lowercase form is not accepted on the command line.
var aliasOnly = map[string]bool{"clienthostname": true, "movesexperimental": true}

// lookup resolves an option spelling (without its dash) to its canonical name.
func lookup(spelling string) (name string, kind prefs.Kind, early, ok bool) {
	name = spelling
	if canonical, ok := prefs.Aliases[name]; ok {
		name = canonical
	} else if aliasOnly[name] {
		return "", 0, false, false
	}
	if pref, ok := prefs.Lookup(name); ok {
		return name, pref.Kind, false, true
	}
	for _, o := range cliOptions {
		if o.name == name {
			return name, o.kind, true, true
		}
	}
	return "", 0, false, false
}

// Parse parses argv (excluding argv[0]) with the rules of uarg.ml's parse
// loop: the option name ends at the first '=', a bool without an attached
// value is true, and any other option without one consumes the next argument
// verbatim, even when it starts with '-'.
func Parse(argv []string) (*Parsed, error) {
	p := &Parsed{Overrides: prefs.CliOverrides{}, Early: map[string][]string{}}
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if !strings.HasPrefix(arg, "-") {
			p.Positionals = append(p.Positionals, arg)
			continue
		}
		spelling, value, attached := strings.Cut(arg, "=")
		// Source registers no -help option: its unknown-option path prints usage instead.
		if spelling == "-help" {
			return nil, ErrHelpRequested
		}
		name, kind, early, ok := lookup(spelling[1:])
		if !ok {
			if message, ok := removed[spelling[1:]]; ok {
				return nil, &ArgError{message}
			}
			return nil, &ArgError{fmt.Sprintf("unknown option `%s'", spelling)}
		}
		switch {
		case attached:
		case kind == prefs.KindBool:
			value = "true"
		case i+1 < len(argv):
			i++
			value = argv[i]
		default:
			return nil, &ArgError{fmt.Sprintf("option `%s' needs an argument", spelling)}
		}
		if want := prefs.Expected(kind, value); want != "" {
			return nil, &ArgError{fmt.Sprintf("wrong argument `%s'; option `%s' expects %s", value, spelling, want)}
		}
		if early {
			p.Early[name] = append(p.Early[name], value)
			if name != "source" && name != "include" {
				continue
			}
		} else {
			p.Overrides[name] = append(p.Overrides[name], value)
		}
		p.ordered = append(p.ordered, preferenceValue{name, value})
	}
	return p, nil
}
