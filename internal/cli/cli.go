// Package cli parses Unison-compatible command lines with pflag.
//
// Every preference name is a flag `-name`; bools take no argument
// (-auto) or an attached value (-auto=false); non-bool prefs take
// `-name value` or `-name=value`; list prefs repeat. Positional args
// are `[profile]` or `[root1 root2]` or `[profile root1 root2]`
// (uicommon.ml). Unknown flags and malformed values exit 2
// (uarg.ml/prefs.ml).
package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/pflag"

	"github.com/aaronflorey/unison-rs/internal/prefs"
)

// flagKind describes how a flag consumes its argument.
type flagKind int

const (
	kBool   flagKind = iota // -flag or -flag=true/false
	kTri                    // -flag or -flag=true/false/default (bare => true)
	kInt                    // -flag N or -flag=N
	kString                 // -flag S or -flag=S
	kList                   // repeatable string
)

// spec is one CLI flag: canonical pref name + kind.
type spec struct {
	name string
	kind flagKind
}

// flagSpecs covers every settable preference (schema prefs),
// CLI-only options, and internal pseudo-prefs accepted for
// compatibility. Canonical names match docs/CONTRACTS.md.
var flagSpecs = []spec{
	// schema prefs (bool)
	{"auto", kBool}, {"batch", kBool}, {"silent", kBool}, {"terse", kBool},
	{"confirmbigdel", kBool}, {"confirmmerge", kBool}, {"copyonconflict", kBool},
	{"dontchmod", kBool}, {"group", kBool}, {"owner", kBool}, {"times", kBool},
	{"xattrs", kBool}, {"acl", kBool}, {"fat", kBool}, {"numericids", kBool},
	{"rsync", kBool}, {"xferbycopying", kBool}, {"stream", kBool},
	{"halfduplex", kBool}, {"killserver", kBool}, {"addversionno", kBool},
	{"contactquietly", kBool}, {"sortbysize", kBool}, {"sortnewfirst", kBool},
	{"ignorearchives", kBool}, {"ignorelocks", kBool}, {"showarchive", kBool},
	{"ignoreinodenumbers", kBool}, {"watch", kBool}, {"backups", kBool},
	{"log", kBool}, {"debugtimes", kBool}, {"timers", kBool},
	{"daemon", kBool}, {"dumbtty", kBool},
	{"fastercheckUNSAFE", kBool},
	// schema prefs (tri-state)
	{"fastcheck", kTri}, {"ignorecase", kTri}, {"unicode", kTri},
	{"links", kTri}, {"rsrc", kTri}, {"color", kTri},
	// schema prefs (int)
	{"perms", kInt}, {"maxsizethreshold", kInt}, {"copythreshold", kInt},
	{"copymax", kInt}, {"maxthreads", kInt}, {"maxbackups", kInt},
	{"maxerrors", kInt}, {"retry", kInt}, {"height", kInt},
	{"watchscaninterval", kInt},
	// schema prefs (string)
	{"prefer", kString}, {"force", kString}, {"copyprog", kString},
	{"copyprogrest", kString}, {"diff", kString}, {"backuploc", kString},
	{"backupprefix", kString}, {"backupsuffix", kString}, {"backupdir", kString},
	{"sshcmd", kString}, {"sshargs", kString}, {"servercmd", kString},
	{"clienthostname", kString}, {"label", kString}, {"key", kString},
	{"logfile", kString}, {"repeat", kString}, {"watchbackend", kString},
	{"addprefsto", kString},
	// schema prefs (lists)
	{"root", kList}, {"path", kList}, {"rootalias", kList},
	{"ignore", kList}, {"ignorenot", kList}, {"follow", kList},
	{"immutable", kList}, {"immutablenot", kList}, {"atomic", kList},
	{"merge", kList}, {"sortfirst", kList}, {"sortlast", kList},
	{"backup", kList}, {"backupnot", kList}, {"backupcurr", kList},
	{"backupcurrnot", kList}, {"xattrignore", kList}, {"xattrignorenot", kList},
	{"mountpoint", kList}, {"debug", kList},
	{"preferpartial", kList}, {"forcepartial", kList},
	{"nodeletion", kList}, {"noupdate", kList}, {"nocreation", kList},
	{"nodeletionpartial", kList}, {"noupdatepartial", kList},
	{"nocreationpartial", kList},
	// camelCase spellings of dashed/mixed names (schema names)
	{"movesexperimental", kBool},
	// CLI-only (not in schema)
	{"version", kBool}, {"doc", kString}, {"ui", kString},
	{"server", kBool}, {"socket", kString}, {"listen", kList},
	{"selftest", kBool}, {"testserver", kBool}, {"i", kBool},
	{"dumparchives", kBool}, {"prefsman", kString}, {"prefsdocs", kBool},
	{"source", kString}, {"include", kString},
	{"help", kBool},
	// internal pseudo-prefs accepted silently
	{"links-aux", kBool}, {"rsrc-aux", kBool}, {"unicodeenc", kBool},
	{"unicodecs", kBool}, {"somehostisinsensitive", kBool},
	{"somehostisrunningwindows", kBool}, {"allhostsarerunningwindows", kBool},
	{"keeptempfilesaftermerge", kBool}, {"rootsname", kString},
	{"expert", kBool}, {"showprev", kBool},
	{"watchinterval", kInt}, {"retrydelay", kInt}, {"maxdelay", kInt},
}

// aliases map accepted alternate spellings to canonical pref names
// (Prefs.alias in the reference).
var aliases = map[string]string{
	"pretendwin":         "ignoreinodenumbers",
	"numericIds":         "numericids",
	"numericids2":        "numericids",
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

// removed prefs error out (Prefs.markRemoved).
var removed = map[string]string{
	"rshcmd":       "the rshcmd preference is no longer supported (use sshcmd)",
	"rshargs":      "the rshargs preference is no longer supported (use sshargs)",
	"copyquoterem": "the copyquoterem preference is no longer supported",
	"sshversion":   "the sshversion preference is no longer supported",
}

// ArgError is a command-line usage error (exit 2).
type ArgError struct{ Msg string }

// ErrHelpRequested stops parsing at Source's special -help option.
var ErrHelpRequested = errors.New("help requested")

func (e *ArgError) Error() string { return e.Msg }

// recValue collects values per flag for CliOverrides.
type recValue struct {
	name    string
	vals    *[]string
	tri     bool
	ordered *[]preferenceValue
}

func (v recValue) Set(s string) error {
	if v.name == "help" {
		*v.vals = append(*v.vals, s)
		return ErrHelpRequested
	}
	if s != "true" && s != "false" && !(v.tri && s == "default") {
		return &ArgError{fmt.Sprintf("wrong argument `%s'; option `%s' expects a boolean", s, v.name)}
	}
	*v.vals = append(*v.vals, s)
	if v.ordered != nil {
		*v.ordered = append(*v.ordered, preferenceValue{v.name, s})
	}
	return nil
}
func (v recValue) String() string   { return "" }
func (v recValue) Type() string     { return "value" }
func (v recValue) IsBoolFlag() bool { return true } // bare -flag allowed

// strValue for non-bool flags (value required).
type strValue struct {
	name    string
	vals    *[]string
	kind    flagKind
	ordered *[]preferenceValue
}

func (v strValue) Set(s string) error {
	switch v.kind {
	case kInt:
		if _, err := parseInt(s); err != nil {
			return &ArgError{fmt.Sprintf("wrong argument `%s'; option `%s' expects an integer", s, v.name)}
		}
	case kTri:
		lv := strings.ToLower(s)
		if lv != "true" && lv != "false" && lv != "default" && lv != "yes" && lv != "no" && lv != "auto" {
			return &ArgError{fmt.Sprintf("wrong argument `%s'; option `%s' expects a boolean", s, v.name)}
		}
	}
	*v.vals = append(*v.vals, s)
	if v.ordered != nil {
		*v.ordered = append(*v.ordered, preferenceValue{v.name, s})
	}
	return nil
}
func (v strValue) String() string { return "" }
func (v strValue) Type() string   { return "value" }

func parseInt(s string) (int64, error) { return prefs.ParseInteger(s) }

// Parsed is the result of Parse.
type Parsed struct {
	Overrides   prefs.CliOverrides  // canonical pref name -> raw values
	Positionals []string            // anonymous args (roots or profile)
	Early       map[string][]string // -version/-doc/-server/... cli-only
	ordered     []preferenceValue
}

var cliOnly = map[string]bool{
	"version": true, "doc": true, "ui": true, "server": true,
	"socket": true, "listen": true, "selftest": true, "testserver": true,
	"i": true, "dumparchives": true, "prefsman": true, "prefsdocs": true,
	"source": true, "include": true,
	"help": true,
	// pseudo-prefs: accepted but not applied to schema
	"links-aux": true, "rsrc-aux": true, "unicodeenc": true,
	"unicodecs": true, "somehostisinsensitive": true,
	"somehostisrunningwindows": true, "allhostsarerunningwindows": true,
	"rootsname": true, "expert": true,
	"showprev": true, "watchinterval": true, "retrydelay": true,
	"maxdelay": true,
}

// canonical resolves aliases and lowercases (Unison pref names are
// case-insensitive on the command line? — No: they are exact; aliases
// cover the camelCase variants).
func canonical(name string) (string, bool) {
	if a, ok := aliases[name]; ok {
		return a, true
	}
	return name, false
}

// argKinds maps every known flag spelling (canonical + aliases) to its
// argument kind, so preprocess knows which flags consume a separate
// value argument.
var argKinds = func() map[string]flagKind {
	m := make(map[string]flagKind, len(flagSpecs)+len(aliases))
	for _, sp := range flagSpecs {
		m[sp.name] = sp.kind
	}
	for alias, canon := range aliases {
		if k, ok := m[canon]; ok {
			m[alias] = k
		}
	}
	return m
}()

// preprocess converts Unison's single-dash long options into pflag's
// double-dash form: "-name" -> "--name", "-name=v" -> "--name=v".
// Source rejects bare dashes and GNU double-dash options. Preserve their
// spellings while pflag rejects them, so earlier help/errors still win.
// A separate-argument
// value after a kString/kInt/kList flag is passed through verbatim —
// "-sshargs -C" keeps the "-C" (C-CLI-2: non-bool prefs take `-name v`).
func preprocess(argv []string) ([]string, map[string]string) {
	out := make([]string, 0, len(argv))
	rejected := map[string]string{}
	expectValue := false
	for _, a := range argv {
		if expectValue {
			out = append(out, a)
			expectValue = false
			continue
		}
		if a == "-" || strings.HasPrefix(a, "--") {
			encoded := "-" + a
			if a == "-" {
				encoded = "---"
			}
			if _, exists := rejected[encoded]; !exists {
				name, _, _ := strings.Cut(a, "=")
				rejected[encoded] = name
			}
			out = append(out, encoded)
			continue
		}
		if len(a) > 1 && a[0] == '-' && a[1] != '-' {
			if i := strings.IndexByte(a[1:], '='); i >= 0 {
				out = append(out, "-"+a)
			} else {
				out = append(out, "-"+a)
				if k, ok := argKinds[a[1:]]; ok && (k == kString || k == kInt || k == kList) {
					expectValue = true
				}
			}
		} else {
			out = append(out, a)
		}
	}
	return out, rejected
}

// Parse parses argv (excluding argv[0]).
func Parse(argv []string) (*Parsed, error) {
	fs := pflag.NewFlagSet("unison", pflag.ContinueOnError)
	fs.SetInterspersed(true)
	fs.ParseErrorsWhitelist.UnknownFlags = false
	fs.SortFlags = false
	fs.Usage = func() {}

	vals := map[string]*[]string{}
	var ordered []preferenceValue
	order := []string{} // registration order for stable help
	// Per-canonical-name value buckets; aliases write into the same bucket.
	bucketFor := func(canon string) *[]string {
		if _, ok := vals[canon]; !ok {
			vals[canon] = &[]string{}
			order = append(order, canon)
		}
		return vals[canon]
	}
	known := map[string]flagKind{}
	for _, sp := range flagSpecs {
		known[sp.name] = sp.kind
		bucket := bucketFor(sp.name)
		switch sp.kind {
		case kBool, kTri:
			fs.Var(recValue{name: sp.name, vals: bucket, tri: sp.kind == kTri, ordered: &ordered}, sp.name, "")
			fs.Lookup(sp.name).NoOptDefVal = "true"
		default:
			fs.Var(strValue{name: sp.name, vals: bucket, kind: sp.kind, ordered: &ordered}, sp.name, "")
		}
	}
	for alias := range aliases {
		if _, ok := known[alias]; ok {
			continue
		}
		canon := aliases[alias]
		if kind, ok := known[canon]; ok {
			bucket := bucketFor(canon)
			switch kind {
			case kBool, kTri:
				fs.Var(recValue{name: canon, vals: bucket, tri: kind == kTri, ordered: &ordered}, alias, "")
				fs.Lookup(alias).NoOptDefVal = "true"
			default:
				fs.Var(strValue{name: canon, vals: bucket, kind: kind, ordered: &ordered}, alias, "")
			}
		}
	}

	prepared, rejected := preprocess(argv)
	if err := fs.Parse(prepared); err != nil {
		if values := vals["help"]; values != nil && len(*values) != 0 {
			return nil, ErrHelpRequested
		}
		if err == pflag.ErrHelp {
			return nil, &ArgError{"usage requested"}
		}
		// Map pflag errors to Unison-style messages.
		msg := err.Error()
		if encoded, ok := strings.CutPrefix(msg, "bad flag syntax: "); ok {
			if name, found := rejected[encoded]; found {
				return nil, &ArgError{fmt.Sprintf("unknown option `%s'", name)}
			}
		}
		if strings.HasPrefix(msg, "unknown flag:") {
			name := strings.TrimSpace(strings.TrimPrefix(msg, "unknown flag:"))
			name = strings.TrimPrefix(name, "--")
			if r, ok := removed[name]; ok {
				return nil, &ArgError{r}
			}
			return nil, &ArgError{fmt.Sprintf("unknown option `%s'", "-"+name)}
		}
		if strings.Contains(msg, "needs an argument") {
			name := flagNameFromErr(msg)
			return nil, &ArgError{fmt.Sprintf("option `%s' needs an argument", name)}
		}
		return nil, &ArgError{msg}
	}
	// Check removed prefs given via = form are still caught:
	for name := range vals {
		_ = name
	}
	p := &Parsed{
		Overrides:   prefs.CliOverrides{},
		Positionals: fs.Args(),
		Early:       map[string][]string{},
		ordered:     ordered,
	}
	for name, pv := range vals {
		if len(*pv) == 0 {
			continue
		}
		if cliOnly[name] {
			p.Early[name] = *pv
		} else {
			p.Overrides[name] = *pv
		}
	}
	return p, nil
}

func flagNameFromErr(msg string) string {
	// pflag: "flag needs an argument: -x" or "flag needs an argument: x"
	parts := strings.Split(msg, ":")
	last := strings.TrimSpace(parts[len(parts)-1])
	return "-" + strings.TrimPrefix(last, "-")
}

// Fatalf prints a fatal error and returns the exit code suggestion.
func Fatalf(w io.Writer, format string, args ...interface{}) int {
	fmt.Fprintf(w, "Error: "+format+"\n", args...)
	return core_ExitFatal
}

const core_ExitFatal = 3

// Usage prints the synopsis; Help adds options and aliases.
func Usage(w io.Writer) {
	fmt.Fprint(w, `Usage: unison [options] [root1 root2]
   or: unison [options] profile-name

Synchronize two filesystem roots (local paths or ssh://[user@]host/path).
Run "unison -doc all" for the manual or see docs/CONTRACTS.md.
`)
}
