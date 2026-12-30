package cli

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/version"
	profileschema "github.com/aaronflorey/unison-rs/pkl"
)

// Documentation belongs to this native port: upstream's profile, archive and
// transport instructions cannot describe Pkl, SQLite or matching Go peers.
var manual = []struct{ name, title, text string }{
	{"about", "About Unison", `This program is a Go port of the Unison v2.53.8 text synchronizer.
It synchronizes two local directories, or a local directory and an SSH peer.
It uses native Pkl profiles, SQLite archives and SHA-256 fingerprints.
Install a matching Go executable on SSH peers. Upstream OCaml executables and
archives cannot be substituted for this port's server or synchronization history.`},
	{"people", "People", `The upstream Unison project was created by Benjamin C. Pierce and contributors.
The Go port and its dependencies retain their own copyright notices. See the
repository's LICENSE, LICENSE.upstream and source notices for attribution.`},
	{"obtaining", "Obtaining Unison", `Build with the Go version declared in go.mod:
  go build ./cmd/unison
Install Pkl 0.33.1 and its pkl.golang schema package for profile evaluation.
The Pkl package must be cached when operating without network access.
Local rsync transfers require an installed rsync executable; -rsync=false
selects built-in copying. SSH roots require an SSH client and a matching Go
server. The standalone executable includes this manual and the profile schema.`},
	{"development", "Community, Maintenance, and Development", `The repository's docs/CONTRACTS.md records behavior and intentional differences.
Run Go tests with go test -race ./internal/... ./cmd/..., and run go vet ./....
python3 scripts/parity.py builds the pinned reference and port, then compares
real local and SSH workflows in disposable containers. Its reports distinguish
failures, skips and incomplete checks. Reference-only health checks do not
establish differential parity. See docs/PARITY.md for executed evidence.`},
	{"copying", "Copying", `Consult LICENSE, LICENSE.upstream and the notices in individual source files
when copying or distributing this project. Preserve the upstream notices for
adapted code and the license notices of bundled dependencies.`},
	{"ack", "Acknowledgements", `This port builds on the Unison project's specification and regression work,
Go, Pkl, SQLite, fsnotify, SSH and rsync. Their maintainers and
contributors are credited in the source and dependency license notices.`},
	{"upgrading", "Upgrading", `Convert upstream .prf assignments to a native .pkl profile. Native profiles
amend the supplied Unison.pkl schema or the sibling schema emitted with the
default profile; keep that schema with the profile. Pkl supports imports and
amendments; its syntax and evaluation rules replace the .prf language.
Upstream archives cannot initialize this port's history. A first run reconciles
the actual replicas; inspect conflicts before accepting propagation.
Go archives record canonical root identities. Use -showarchive to inspect them
and -rootalias 'new-canonical-name -> old-canonical-name' when relocating roots.
Keep the state directory and preserve all archives when resolving duplicates.
SSH application-version suffixes (-addversionno) are separate from wire-version
compatibility; both the selected executable and protocol must be suitable.`},
	{"tutorial", "Tutorial", `Start with disposable directories:
  mkdir left right
  printf 'hello\n' > left/example
  unison left right
Review the proposed directions, then press g to propagate. -batch skips questions
and unresolved conflicts; -auto automatically advances nonconflicting rows.
An ordinary invocation creates default.pkl in the state directory before root
validation. It retains the schema amendment, not your command-line values.
To save roots, append native Pkl assignments to that profile, for example:
  roots = new Listing {
    "/absolute/left"
    "/absolute/right"
  }
Named profiles use <name>.pkl; an existing exact filename takes precedence.
Run unison profile-name to use one, or unison -i to choose interactively.`},
	{"basics", "Basic Concepts", `A root is one replica directory. Paths are relative to each root. Archives
record the last common history, which distinguishes deletion from creation.
Keep the state directory between runs. Losing history can turn a deletion into
a new file or expose conflicts that were previously resolved.
Unchanged files stay unchanged. One-sided changes propagate; incompatible
changes on both sides remain conflicts until a direction or merge resolves them.
-prefer and -force choose directions; partial rules associate a PATHSPEC with
a root selector. -times synchronizes file modification times, not directory times.
Ignore rules exclude names from synchronization; -ignorenot can reinclude them.
Patterns use Name, Path, BelowPath or Regex. -path selects literal subpaths.
GUI, socket transport and cross-implementation archive/wire reuse are excluded.`},
	{"failures", "Invariants", `Transfers stage and verify data before replacement. Backups and destination
revalidation can prevent replacement when the detected version has changed.
A synchronization is not one transaction across both replicas: successful items
may be saved while another item fails. Fix the reported problem and run again.
Do not remove an archive or lock merely to suppress a diagnostic; preserve
history when investigating an interrupted run or duplicate archives.
Exit codes are 0 for success, 1 for skipped items or unresolved conflicts,
2 for nonfatal propagation failures, and 3 for fatal synchronization errors.
Argument errors and -help exit 2. Server initialization failures exit 1.
Diagnostics describe individual failures; a nonzero exit needs attention.`},
	{"running", "Running Unison", `Usage: unison [options] [root1 root2]
   or: unison [options] profile-name
   or: unison [options] profile-name root1 root2
Positional, profile and repeated -root values must identify exactly two roots.
Boolean flags accept -name or -name=true/false. Tri-state flags consume one
value like other flags: -name value or -name=value. Repeat
list flags to append values; scalar command-line values override the profile.
Local paths are canonicalized. For SSH, ssh://user@host/path is relative to
the home directory on the host and ssh://user@host//path is absolute. The
host must have this program installed: by default it is started under the
name this program was run as, found on the remote PATH.
-servercmd supplies remote-shell command text; quote executable paths with
spaces for the remote shell. -sshargs uses space/backslash splitting, not
shell quote grouping. Remote copies use verified frames, not rsync deltas.
UNISON selects the state directory; absence defaults to HOME/.unison on Unix.
An empty UNISON fails directory creation. Without both HOME and UNISON,
Unix startup fails before argument parsing. Empty backup environment values
select the working directory: precedence is UNISONBACKUPDIR, UNISONMIRRORDIR,
backupdir, then the state's backup directory.
-repeat and native daemon/watch preferences schedule further scans in the
foreground. Notifications request scans; scans determine actual changes.
Use -help for options, -doc preferences for the annotated native schema,
or -doc all for this manual, options and schema.`},
}

func schemaDescriptions() map[string]string {
	docs := map[string]string{}
	var comment []string
	for line := range strings.SplitSeq(profileschema.Profile, "\n") {
		if text, ok := strings.CutPrefix(line, "///"); ok {
			comment = append(comment, strings.TrimSpace(text))
			continue
		}
		name, _, ok := strings.Cut(line, ":")
		if ok && name != "" && strings.IndexFunc(name, func(r rune) bool {
			return r < 'A' || r > 'Z' && r < 'a' || r > 'z'
		}) < 0 {
			docs[strings.ToLower(name)] = strings.Join(comment, " ")
		}
		comment = nil
	}
	docs["root"] = docs["roots"]
	docs["rootalias"] = "Map canonical archive root identities (from -> to)."
	return docs
}

// ShortUsage is the compact usage text printed with startup argument errors
// (uitext.ml), including the interactive-profile hint.
func ShortUsage() string {
	return `Usage: unison [options]
    or unison root1 root2 [options]
    or unison profilename [options]

For a list of options, type "unison -help".
For a tutorial on basic usage, type "unison -doc tutorial".
For other documentation, type "unison -doc topics".
To start interactive profile selection, type "unison -i".`
}

// Help includes accepted options and their argument forms without starting Pkl.
func Help(w io.Writer) {
	fmt.Fprint(w, `Usage: unison [options] [root1 root2]
   or: unison [options] profile-name

Synchronize two filesystem roots (local paths or ssh://[user@]host/path).
Run "unison -doc all" for the manual or see docs/CONTRACTS.md.
`)
	fmt.Fprintln(w, "\nOptions (repeatable arguments append; see -doc preferences for defaults):")
	argument := map[prefs.Kind]string{prefs.KindBool: "[=true|false]", prefs.KindTriState: "true|false|default", prefs.KindInt: "number", prefs.KindString: "value", prefs.KindList: "value (repeatable)"}
	docs := schemaDescriptions()
	for _, pref := range prefs.Preferences {
		if text, public := docs[strings.ToLower(pref.Name)]; public && !aliasOnly[pref.Name] {
			fmt.Fprintf(w, "  -%-23s %-25s %s\n", pref.Name, argument[pref.Kind], text)
		}
	}
	for _, o := range cliOptions {
		if o.help != "" {
			fmt.Fprintf(w, "  -%-23s %-25s %s\n", o.name, argument[o.kind], o.help)
		}
	}
	fmt.Fprintln(w, "\nAliases:")
	for _, name := range slices.Sorted(maps.Keys(prefs.Aliases)) {
		fmt.Fprintf(w, "  -%s -> -%s\n", name, prefs.Aliases[name])
	}
}

// PrintEarly handles -version, -prefsdocs, -prefsman and -doc, which print
// before any state is created, and reports whether one ran.
func (p *Parsed) PrintEarly(stdout, stderr io.Writer) bool {
	if _, ok := p.Early["version"]; ok {
		fmt.Fprintf(stdout, "unison version %s\n", version.Full)
		return true
	}
	if _, ok := p.Early["prefsdocs"]; ok {
		preferenceDocumentation(stderr, "tex")
		return true
	}
	if values, ok := p.Early["prefsman"]; ok {
		// Source's unknown prefsman formats deliberately produce no output.
		if format := values[len(values)-1]; format == "short" || format == "full" {
			preferenceDocumentation(stdout, format)
		}
		return true
	}
	if values, ok := p.Early["doc"]; ok {
		documentation(stdout, values[len(values)-1])
		return true
	}
	return false
}

func documentation(w io.Writer, topic string) {
	if topic == "topics" {
		fmt.Fprintln(w, "Documentation topics:")
		for _, entry := range manual {
			fmt.Fprintf(w, "  %-14s %s\n", entry.name, entry.title)
		}
		fmt.Fprintln(w, "  preferences    Native profile schema and defaults\n  all            Full native manual, options and schema")
		return
	}
	for _, entry := range manual {
		if topic == entry.name || topic == "all" {
			fmt.Fprintf(w, "%s\n\n%s\n\n", entry.title, entry.text)
			if topic != "all" {
				return
			}
		}
	}
	if topic == "all" {
		Help(w)
	}
	if topic == "all" || topic == "preferences" {
		fmt.Fprintf(w, "\nNative profile schema\n\n%s\n", profileschema.Profile)
		return
	}
	fmt.Fprintf(w, "Documentation topic %s not recognized:\nType \"unison -doc topics\" for a list\n", topic)
}
