// Package prefs wires profile loading together: the generated Pkl
// types, evaluator invocation, CLI overrides and tri-state resolution.
// A Profile value is the result of: schema defaults <- profile file <-
// command line (scalars override; list prefs append, matching Prefs.add
// semantics in ubase/prefs.ml).
package prefs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/apple/pkl-go/pkl"

	"github.com/aaronflorey/unison-rs/internal/prefs/tristate"
	"github.com/aaronflorey/unison-rs/internal/replica"
)

// CliOverrides holds raw values collected from the command line:
// canonical pref name -> list of string values.
type CliOverrides map[string][]string

type LoadOptions struct {
	PrepareOverrides func() error
	IgnoreProfile    bool
}

// StateDir is the Unison state directory ($UNISON or ~/.unison).
func StateDir() string {
	return replica.StateDirectory()
}

// ProfileNotFoundError is returned when a named profile is absent
// (reference exits 1 on this path — uicommon.ml getProfile).
type ProfileNotFoundError struct {
	Profile, Path string
}

func (e *ProfileNotFoundError) Error() string {
	return fmt.Sprintf("profile '%s' does not exist (looking for file %s)", e.Profile, e.Path)
}

// ProfilePath accepts an existing filename before adding the profile suffix.
func ProfilePath(stateDir, name string) string {
	path := filepath.Join(stateDir, name)
	if _, err := os.Stat(path); err == nil {
		return path
	}
	if strings.HasSuffix(path, ".prf") {
		return path
	}
	if _, err := os.Stat(path + ".pkl"); err != nil {
		if _, err := os.Stat(path + ".prf"); err == nil {
			return path + ".prf"
		}
	}
	return path + ".pkl"
}

func isPRF(path string) (bool, error) {
	switch filepath.Ext(path) {
	case ".prf":
		return true, nil
	case ".pkl":
		return false, nil
	}
	// Exact filenames without a profile suffix can also be native Pkl modules.
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	header := strings.TrimSpace(strings.TrimPrefix(string(data), "\xef\xbb\xbf"))
	for _, prefix := range []string{"//", "/*", "@", "amends ", "extends ", "module ", "import "} {
		if strings.HasPrefix(header, prefix) {
			return false, nil
		}
	}
	return true, nil
}

func profileEvaluatorOptions(opts *pkl.EvaluatorOptions) {
	if opts.Properties == nil {
		opts.Properties = map[string]string{}
	}
	opts.Properties["unison.localCanonicalHostName"] = replica.CanonicalHostName()
}

// LoadProfile evaluates the profile file (if present) and applies
// overrides. A missing non-default profile is an error, matching
// uicommon.ml getProfile.
func LoadProfile(ctx context.Context, stateDir, profile string, cli CliOverrides, options ...LoadOptions) (*Profile, error) {
	var option LoadOptions
	if len(options) > 0 {
		option = options[0]
	}
	if option.IgnoreProfile {
		if option.PrepareOverrides != nil {
			if err := option.PrepareOverrides(); err != nil {
				return nil, err
			}
		}
		prof := DefaultProfile()
		applyFATDefaults(&prof, cli)
		if err := ApplyCLI(&prof, cli); err != nil {
			return nil, err
		}
		return &prof, nil
	}
	var prof *Profile
	path := ProfilePath(stateDir, profile)
	if _, err := os.Stat(path); os.IsNotExist(err) && profile == "default" {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("creating default profile: %w", err)
		}
		schema, err := profileSchema(filepath.Dir(path))
		if err != nil {
			return nil, fmt.Errorf("creating default profile: %w", err)
		}
		if err := createProfileFile(path, []byte("amends "+strconv.Quote(schema)+"\n")); err != nil && !os.IsExist(err) {
			return nil, fmt.Errorf("creating default profile: %w", err)
		}
	}
	if _, err := os.Stat(path); err == nil {
		legacy, err := isPRF(path)
		if err != nil {
			return nil, err
		}
		var profileValues CliOverrides
		if legacy {
			profileValues, err = ReadPRF(stateDir, path)
			if err != nil {
				return nil, err
			}
		}
		if option.PrepareOverrides != nil {
			if err := option.PrepareOverrides(); err != nil {
				return nil, err
			}
		}
		if legacy {
			prof := DefaultProfile()
			applyFATDefaults(&prof, profileValues, cli)
			if err := ApplyCLI(&prof, profileValues); err != nil {
				return nil, err
			}
			if err := ApplyCLI(&prof, cli); err != nil {
				return nil, err
			}
			return &prof, nil
		}
		var fat *bool
		if values := cli["fat"]; len(values) > 0 {
			value, err := strconv.ParseBool(values[len(values)-1])
			if err != nil {
				return nil, fmt.Errorf("fat: %w", err)
			}
			fat = &value
		}
		evaluator, err := pkl.NewEvaluator(ctx, pkl.PreconfiguredOptions, profileEvaluatorOptions)
		if err != nil {
			return nil, fmt.Errorf("pkl evaluator: %w", err)
		}
		defer evaluator.Close()
		source := ModuleSource(path)
		if fat != nil {
			// Evaluate derived defaults with the final FAT value; explicit profile values still win.
			source = pkl.TextSource("amends " + strconv.Quote(pkl.FileSource(path).Uri.String()) + "\nfat = " + strconv.FormatBool(*fat) + "\n")
		}
		p, err := Load(ctx, evaluator, source)
		if err != nil {
			return nil, fmt.Errorf("loading profile %s: %w", path, err)
		}
		prof = &p
	} else {
		if profile != "default" {
			return nil, &ProfileNotFoundError{Profile: profile, Path: path}
		}
		return nil, fmt.Errorf("loading profile %s: %w", path, err)
	}
	if err := ApplyCLI(prof, cli); err != nil {
		return nil, err
	}
	for _, pattern := range prof.InteractiveIgnore {
		decoded, err := decodeIgnoreRule(pattern)
		if err != nil {
			return nil, err
		}
		prof.Ignore = append(prof.Ignore, decoded)
	}
	return prof, nil
}

func applyFATDefaults(prof *Profile, overrides ...CliOverrides) {
	for i := len(overrides) - 1; i >= 0; i-- {
		if values := overrides[i]["fat"]; len(values) > 0 {
			if values[len(values)-1] == "true" {
				prof.Perms, prof.Dontchmod, prof.Ignoreinodenumbers = 0, true, true
				prof.Ignorecase, prof.Links = "true", "false"
			}
			return
		}
	}
}

// DefaultProfile returns schema defaults without an evaluator spin-up;
// keep in sync with pkl/Unison.pkl.
func DefaultProfile() Profile {
	return Profile{
		ClientHostName: replica.CanonicalHostName(),
		Roots:          []string{}, Path: []string{},
		Fastcheck: "default", Ignorecase: "default", Unicode: "default",
		Links: "default", Rsrc: "default", Dumbtty: "default", Color: "default",
		Confirmbigdel: true, Perms: 0o1777,
		Xattrignore:      []string{"Regex !(security|trusted)[.].*", "Path !system.posix_acl_*"},
		Maxsizethreshold: -1, Copythreshold: -1, Copymax: 1,
		Xferbycopying: true, Rsync: true, Stream: true,
		Copyprog:     "rsync --partial --inplace --compress",
		Copyprogrest: "rsync --partial --append-verify --compress",
		Maxthreads:   0, Maxerrors: 1, Maxbackups: 2,
		Backuploc: "central", Backupprefix: ".bak.$VERSION.",
		Sshcmd: "ssh",
		Log:    true, Logfile: "unison.log",
		Height: 15, Diff: "diff -u OLDER NEWER",
		WatchBackend: "fsnotify", WatchScanInterval: 300,
		Daemon: false,
	}
}

// profileField returns the struct field whose Pkl tag matches
// name. CLI canonical names are lowercase while new-preference schema
// names are camelCase (watchBackend, watchScanInterval, clientHostName,
// movesExperimental), so tags match case-insensitively — no two schema
// tags collide under case folding.
func profileField(name string) (reflect.StructField, bool) {
	t := reflect.TypeFor[Profile]()
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if strings.EqualFold(field.Tag.Get("pkl"), name) {
			return field, true
		}
	}
	return reflect.StructField{}, false
}

// ApplyCLI applies command-line overrides to a profile.
func ApplyCLI(prof *Profile, cli CliOverrides) error {
	profile := reflect.ValueOf(prof).Elem()
	for name, vals := range cli {
		if name == "root" {
			prof.Roots = append(prof.Roots, vals...)
			continue
		}
		field, ok := profileField(name)
		if !ok {
			return fmt.Errorf("unknown preference %q", name)
		}
		f := profile.Field(field.Index[0])
		for _, val := range vals {
			if err := setField(f, name, val); err != nil {
				return err
			}
		}
	}
	return nil
}

func setField(f reflect.Value, name, val string) error {
	switch f.Kind() {
	case reflect.Bool:
		b, err := parseBool(val)
		if err != nil {
			return fmt.Errorf("wrong argument `%s'; option `%s' expects a boolean", val, name)
		}
		f.SetBool(b)
	case reflect.Int, reflect.Int64:
		n, err := ParseInteger(val)
		if err != nil {
			return fmt.Errorf("wrong argument `%s'; option `%s' expects an integer", val, name)
		}
		f.SetInt(n)
	case reflect.String:
		f.SetString(val)
	case reflect.Slice:
		if f.Type().Elem().Kind() == reflect.String {
			f.Set(reflect.Append(f, reflect.ValueOf(val)))
			return nil
		}
		return fmt.Errorf("preference %q has unsupported slice type", name)
	default:
		return fmt.Errorf("preference %q cannot be set from the command line", name)
	}
	return nil
}

// parseBool parses a CLI bool value (Prefs string2bool).
func parseBool(s string) (bool, error) {
	switch strings.ToLower(s) {
	case "true", "yes", "y", "on":
		return true, nil
	case "false", "no", "n", "off":
		return false, nil
	}
	return strconv.ParseBool(s)
}

// Tristate resolves a TriState to bool via the default function.
func Tristate(ts tristate.TriState, def bool) bool {
	switch ts {
	case "true":
		return true
	case "false":
		return false
	default:
		return def
	}
}

// ModuleSource references a .pkl profile file.
func ModuleSource(path string) *pkl.ModuleSource {
	return pkl.FileSource(path)
}
