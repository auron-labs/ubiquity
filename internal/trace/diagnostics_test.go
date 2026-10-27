package trace

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestDebugModuleQualifiers(t *testing.T) {
	for _, tc := range []struct {
		name          string
		modules, want []string
	}{
		{"none", nil, nil},
		{"update", []string{"update"}, []string{"", "update"}},
		{"update-plus", []string{"update+"}, []string{"", "update", "update+"}},
		{"all", []string{"all"}, []string{"", "update", "recon", "copy"}},
		{"all-plus", []string{"all+"}, []string{"", "update", "update+", "recon", "copy", "copy+"}},
		{"verbose", []string{"verbose"}, []string{"", "update", "update+", "recon", "copy", "copy+"}},
		{"double-plus", []string{"update++"}, []string{"", "update+"}},
		{"case-sensitive", []string{"UPDATE"}, []string{""}},
		{"unknown", []string{"unknown"}, []string{""}},
		{"empty", []string{""}, []string{""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var console bytes.Buffer
			l := New(t.TempDir(), &console)
			defer l.Close()
			l.Configure(Config{Debug: tc.modules})
			for _, module := range []string{"", "update", "update+", "recon", "copy", "copy+"} {
				message := module
				if message == "" {
					message = "generic"
				}
				l.Debugf(module, "%s event\n", message)
				if strings.Contains(console.String(), message+" event\n") != slices.Contains(tc.want, module) {
					t.Fatalf("module %q: %s", module, console.String())
				}
			}
		})
	}
}

func TestDebugClockAndChannelSeparation(t *testing.T) {
	dir := t.TempDir()
	var console bytes.Buffer
	l := New(dir, &console)
	defer l.Close()
	l.Configure(Config{Enabled: true, Filename: "actions", Debug: []string{"update"}, DebugTimes: true, Timers: true})
	l.Debugf("update", "scanned f\n")
	finish := l.Timer("Collecting changes")
	finish()
	for _, pattern := range []string{
		`\A\[[0-9]{2}:[0-9]{2}:[0-9]{2}: update\] scanned f\n`,
		`\[[0-9]{2}:[0-9]{2}:[0-9]{2}\] Collecting changes\.\.\.\n`,
		`\[[0-9]{2}:[0-9]{2}:[0-9]{2}\] Collecting changes \([0-9]+\.[0-9]{2} seconds\)\n`,
	} {
		if !regexp.MustCompile(pattern).MatchString(console.String()) {
			t.Fatalf("missing %s: %s", pattern, console.String())
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "actions")); !os.IsNotExist(err) {
		t.Fatalf("diagnostics opened action log: %v", err)
	}
	if err := l.File("rendered action\n"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "actions"))
	if err != nil || string(data) != "rendered action\n" {
		t.Fatalf("log contains diagnostics: %q %v", data, err)
	}
	if strings.Contains(console.String(), "rendered action") {
		t.Fatal("already rendered action echoed")
	}
}

func TestDebugOverridesConsoleSuppression(t *testing.T) {
	var console bytes.Buffer
	l := New(t.TempDir(), &console)
	defer l.Close()
	l.Configure(Config{Silent: true, Terse: true, Debug: []string{"unknown"}})
	for _, emit := range []func(string) error{l.Only, l.Log, l.Verbose} {
		if err := emit("visible\n"); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.File("already displayed\n"); err != nil {
		t.Fatal(err)
	}
	if console.String() != strings.Repeat("visible\n", 3) {
		t.Fatalf("console %q", console.String())
	}
}

func TestTerseAndSilentSuppressTimers(t *testing.T) {
	for _, config := range []Config{{Timers: true, Terse: true}, {Timers: true, Silent: true}, {Timers: true, Terse: true, Debug: []string{"all"}}} {
		var console bytes.Buffer
		l := New(t.TempDir(), &console)
		l.Configure(config)
		l.Timer("Collecting changes")()
		l.Close()
		if console.Len() != 0 {
			t.Fatalf("timer was not suppressed: %s", console.String())
		}
	}
}
