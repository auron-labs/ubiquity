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
	"slices"
	"strconv"
	"strings"

	"github.com/apple/pkl-go/pkl"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/prefs/tristate"
)

// CliOverrides maps canonical preference names to their values in order.
type CliOverrides map[string][]string

type LoadOptions struct {
	// PrepareOverrides runs after the profile file is read and returns the
	// command-line values to apply on top of it.
	PrepareOverrides func() (CliOverrides, error)
	IgnoreProfile    bool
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
	header := strings.TrimSpace(strings.TrimPrefix(string(data), utf8BOM))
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
	opts.Properties["unison.localCanonicalHostName"] = core.CanonicalHostName()
}

// LoadProfile evaluates the profile file (if present) and applies
// overrides. A missing non-default profile is an error, matching
// uicommon.ml getProfile.
func LoadProfile(ctx context.Context, stateDir, profile string, cli CliOverrides, options ...LoadOptions) (*Profile, error) {
	var option LoadOptions
	if len(options) > 0 {
		option = options[0]
	}
	var err error
	if option.IgnoreProfile {
		if option.PrepareOverrides != nil {
			if cli, err = option.PrepareOverrides(); err != nil {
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
	path := ProfilePath(stateDir, profile)
	if _, err := os.Stat(path); os.IsNotExist(err) && profile == "default" {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("creating default profile: %w", err)
		}
		schema, err := profileSchema(filepath.Dir(path))
		if err != nil {
			return nil, fmt.Errorf("creating default profile: %w", err)
		}
		if err := createProfileFile(path, []byte("amends "+pklString(schema)+"\n")); err != nil && !os.IsExist(err) {
			return nil, fmt.Errorf("creating default profile: %w", err)
		}
	}
	if _, err := os.Stat(path); err != nil {
		if profile != "default" {
			return nil, &ProfileNotFoundError{Profile: profile, Path: path}
		}
		return nil, fmt.Errorf("loading profile %s: %w", path, err)
	}
	legacy, err := isPRF(path)
	if err != nil {
		return nil, err
	}
	var profileValues CliOverrides
	if legacy {
		if profileValues, err = ReadPRF(stateDir, path); err != nil {
			return nil, err
		}
	}
	if option.PrepareOverrides != nil {
		if cli, err = option.PrepareOverrides(); err != nil {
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
	evaluator, err := pkl.NewEvaluator(ctx, pkl.PreconfiguredOptions, profileEvaluatorOptions)
	if err != nil {
		return nil, fmt.Errorf("pkl evaluator: %w", err)
	}
	defer evaluator.Close()
	source := pkl.FileSource(path)
	if fat, ok := lastFAT(cli); ok {
		// Evaluate derived defaults with the final FAT value; explicit profile values still win.
		source = pkl.TextSource("amends " + pklString(source.Uri.String()) + "\nfat = " + strconv.FormatBool(fat) + "\n")
	}
	prof, err := Load(ctx, evaluator, source)
	if err != nil {
		return nil, fmt.Errorf("loading profile %s: %w", path, err)
	}
	if err := ApplyCLI(&prof, cli); err != nil {
		return nil, err
	}
	for _, pattern := range prof.InteractiveIgnore {
		decoded, err := decodeIgnoreRule(pattern)
		if err != nil {
			return nil, err
		}
		prof.Ignore = append(prof.Ignore, decoded)
	}
	return &prof, nil
}

// lastFAT returns the final fat assignment; later override sets win.
func lastFAT(overrides ...CliOverrides) (fat, ok bool) {
	for _, override := range slices.Backward(overrides) {
		if values := override["fat"]; len(values) > 0 {
			return values[len(values)-1] == "true", true
		}
	}
	return false, false
}

// applyFATDefaults mirrors the fat-derived defaults in pkl/Unison.pkl for
// profiles that are not evaluated by Pkl.
func applyFATDefaults(prof *Profile, overrides ...CliOverrides) {
	if fat, _ := lastFAT(overrides...); fat {
		prof.Perms, prof.Dontchmod, prof.Ignoreinodenumbers = 0, true, true
		prof.Ignorecase, prof.Links = tristate.True, tristate.False
	}
}

// DefaultProfile returns schema defaults without an evaluator spin-up;
// TestBuiltinDefaultsMatchSchema checks it against pkl/Unison.pkl.
func DefaultProfile() Profile {
	return Profile{
		ClientHostName: core.CanonicalHostName(),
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

// ApplyCLI applies preference values (from the command line or a .prf file)
// to a profile: scalars take the last value, lists append.
func ApplyCLI(prof *Profile, values CliOverrides) error {
	profile := reflect.ValueOf(prof).Elem()
	for name, vals := range values {
		pref, ok := Lookup(name)
		if !ok {
			return fmt.Errorf("unknown preference %q", name)
		}
		f := profile.Field(pref.field.Index[0])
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
		b, err := ParseBool(val)
		if err != nil {
			return fmt.Errorf("wrong argument `%s'; option `%s' expects a boolean", val, name)
		}
		f.SetBool(b)
	case reflect.Int:
		n, err := ParseInteger(val)
		if err != nil {
			return fmt.Errorf("wrong argument `%s'; option `%s' expects an integer", val, name)
		}
		f.SetInt(n)
	case reflect.String:
		if f.Type() == triStateType {
			val = normalizeTriState(val)
		}
		f.SetString(val)
	case reflect.Slice:
		f.Set(reflect.Append(f, reflect.ValueOf(val)))
	}
	return nil
}

// Tristate resolves a TriState, using def for "default".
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
