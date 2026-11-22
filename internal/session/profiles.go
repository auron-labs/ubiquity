package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/aaronflorey/unison-rs/internal/prefs"
)

type profileChoice struct {
	name, key, label string
	roots            []string
}

// LoadInteractive selects a profile before loading synchronization settings.
// A nil result means the user chose to leave without selecting a profile.
func LoadInteractive(ctx context.Context, stateDir string, ov prefs.CliOverrides, out io.Writer, options ...prefs.LoadOptions) (*Settings, error) {
	cli := prefs.DefaultProfile()
	if err := prefs.ApplyCLI(&cli, ov); err != nil {
		return nil, err
	}
	dumb := prefs.Tristate(cli.Dumbtty, os.Getenv("EMACS") != "")
	in, restore := newTextInput(ctx, out, !dumb)
	defer restore()
	name, err := in.chooseProfile(ctx, stateDir, prefs.Tristate(cli.Color, terminalColors(out, os.Stderr, dumb)))
	if err != nil || name == "" {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s, err := load(ctx, stateDir, nil, ov, name, options...)
	if err != nil {
		return nil, err
	}
	s.input = in
	return s, nil
}

func (in *textInput) chooseProfile(ctx context.Context, stateDir string, color bool) (string, error) {
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return "", err
	}
	files, err := os.ReadDir(stateDir)
	if err != nil {
		return "", err
	}
	var profiles []profileChoice
	reserved := map[int64]string{}
	seen := map[string]bool{}
	for _, file := range files {
		name := file.Name()
		ext := filepath.Ext(name)
		if file.IsDir() || (ext != ".pkl" && ext != ".prf") || strings.HasPrefix(name, ".#") || strings.HasPrefix(name, ".unison.") {
			continue
		}
		name = strings.TrimSuffix(name, ext)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		path := prefs.ProfilePath(stateDir, name)
		profile, err := prefs.LoadProfile(ctx, stateDir, name, nil)
		if err != nil {
			fmt.Fprintf(in.out, "Warning: Error when reading list of profiles.\nSkipping file with error: %s\n\n%v\n\n", path, err)
			continue
		}
		if profile.Key != "" {
			key, err := prefs.ParseInteger(profile.Key)
			if err != nil || key < 0 || key > 9 {
				return "", fmt.Errorf("Error scanning profile %s:\nValue of 'key' preference must be a single digit (0-9), not %s", filepath.Base(path), profile.Key)
			}
			if previous, exists := reserved[key]; exists {
				return "", fmt.Errorf("Error scanning profile %s:\nshortcut key %s is already bound to profile %s", filepath.Base(path), profile.Key, previous)
			}
			reserved[key] = name
		}
		profiles = append(profiles, profileChoice{name, profile.Key, profile.Label, profile.Roots})
	}
	if len(profiles) == 0 {
		return "default", nil
	}
	if len(profiles) > 10 {
		fmt.Fprintf(in.out, "You have too many profiles in %s for interactive selection. Please specify profile or roots on command line.\nThe profile names are:\n", stateDir)
		for _, profile := range profiles {
			fmt.Fprintln(in.out, "  "+profile.name)
		}
		return "default", nil
	}
	assignProfileKeys(profiles, reserved)
	styled := func(value, code string) string {
		if color {
			return "\x1b[" + code + "m" + value + "\x1b[0m"
		}
		return value
	}
	fmt.Fprintln(in.out, "Available profiles:\n key:  profilename         label")
	for _, profile := range profiles {
		fmt.Fprintf(in.out, "  %s :  %s  %s\n", styled(profile.key, "1"), styled(fmt.Sprintf("%-18s", profile.name), "1"), styled(profile.label, "1;34"))
		for i, root := range profile.roots {
			fmt.Fprintf(in.out, "         root %d = %s\n", i+1, root)
		}
	}
	for {
		fmt.Fprint(in.out, "Select a profile [n] ")
		key, err := in.key()
		if err != nil {
			return "", err
		}
		fmt.Fprintln(in.out, key)
		switch key {
		case "", "n", "/":
			fmt.Fprintln(in.out, "\nNo profile selected")
			return "", nil
		case "q":
			return "", errors.New("Interrupted!")
		}
		for _, profile := range profiles {
			if key == profile.key {
				fmt.Fprintf(in.out, "\nProfile %s selected\n\n", profile.name)
				return profile.name, nil
			}
		}
		fmt.Fprintln(in.out, "Choose a listed key, n for no profile, or q to quit.")
	}
}

func assignProfileKeys(profiles []profileChoice, reserved map[int64]string) {
	next := int64(0)
	for i := range profiles {
		if profiles[i].key != "" {
			continue
		}
		if profiles[i].name == "default" {
			profiles[i].key = "d"
			continue
		}
		profiles[i].key = strconv.FormatInt(next, 10)
		for {
			next++
			if _, exists := reserved[next]; !exists {
				break
			}
		}
	}
	// The source reverses profile order before its stable sort by key.
	for a, b := 0, len(profiles)-1; a < b; a, b = a+1, b-1 {
		profiles[a], profiles[b] = profiles[b], profiles[a]
	}
	sort.SliceStable(profiles, func(i, j int) bool { return profiles[i].key < profiles[j].key })
}
