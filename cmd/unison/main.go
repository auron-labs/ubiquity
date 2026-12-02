// unison is a Go port of the Unison file synchronizer
// (github.com/bcpierce00/unison v2.53.8). See docs/CONTRACTS.md.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/aaronflorey/unison-rs/internal/cli"
	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/daemon"
	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/server"
	"github.com/aaronflorey/unison-rs/internal/session"
	"github.com/aaronflorey/unison-rs/internal/trace"
	versioninfo "github.com/aaronflorey/unison-rs/internal/version"
)

const version = versioninfo.Full

func main() {
	os.Exit(run())
}

func run() int {
	// Source initializes its state-directory value before parsing options.
	// On Unix, an absent HOME is fatal unless UNISON is present (even empty).
	if _, stateSet := os.LookupEnv("UNISON"); !stateSet && runtime.GOOS != "windows" {
		if _, homeSet := os.LookupEnv("HOME"); !homeSet {
			fmt.Fprintln(os.Stderr, "unison: Environment variable HOME not found")
			return 2
		}
	}
	parsed, err := cli.Parse(os.Args[1:])
	if err != nil {
		if errors.Is(err, cli.ErrHelpRequested) {
			cli.Help(os.Stdout)
			return 2
		}
		ae := &cli.ArgError{}
		if errors.As(err, &ae) {
			fmt.Fprintf(os.Stderr, "unison: %s.\n", ae.Msg)
			cli.Help(os.Stdout)
			return 2
		}
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	early := parsed.Early

	if _, ok := early["version"]; ok {
		fmt.Printf("unison version %s\n", version)
		return 0
	}
	if _, ok := early["prefsdocs"]; ok {
		cli.PreferenceDocumentation(os.Stderr, "tex")
		return 0
	}
	if values, ok := early["prefsman"]; ok {
		if len(values) > 0 {
			format := values[len(values)-1]
			if format == "short" || format == "full" {
				cli.PreferenceDocumentation(os.Stdout, format)
			}
		}
		return 0
	}
	if v, ok := early["doc"]; ok {
		return printDoc(v)
	}
	stateDir := core.StateDir()
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, "unison: creating state directory:", err)
		if _, serverMode := early["server"]; serverMode {
			return 1 // main.ml server startup uses catch_all, unlike normal UI startup
		}
		return 3
	}
	if _, ok := early["server"]; ok {
		return server.Run(os.Stdin, os.Stdout, os.Stderr)
	}
	if v, ok := early["socket"]; ok {
		_ = v
		fmt.Fprintln(os.Stderr, "unison: socket server mode is not supported (use ssh:// roots)")
		return 1
	}
	if ui, ok := early["ui"]; ok {
		if len(ui) > 0 && ui[len(ui)-1] != "text" {
			fmt.Fprintln(os.Stderr, "unison: this build supports only '-ui text'")
			return 1
		}
	}

	// SIGINT/SIGTERM cancel the (daemon or single-shot) context —
	// daemon mode shuts down cleanly after the in-flight run.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logger := trace.New(stateDir, os.Stderr)
	defer logger.Close()
	ctx = trace.WithLogger(ctx, logger)
	var s *session.Settings
	testValues, testPresent := early["selftest"]
	runTests := len(testValues) > 0 && testValues[len(testValues)-1] == "true"
	var testDirectories []string
	defer func() {
		for _, dir := range testDirectories {
			os.RemoveAll(dir)
		}
	}()
	loadOptions := prefs.LoadOptions{IgnoreProfile: testPresent, PrepareOverrides: func() error {
		if err := parsed.ExpandFiles(stateDir); err != nil {
			return err
		}
		if !runTests {
			return nil
		}
		dir, err := os.MkdirTemp("", "unisontest-")
		if err != nil {
			return err
		}
		testDirectories = append(testDirectories, dir)
		if len(parsed.Positionals) < 2 && len(parsed.Overrides["root"]) == 0 {
			parsed.Overrides["root"] = []string{filepath.Join(dir, "a"), filepath.Join(dir, "b")}
			parsed.Overrides["logfile"] = []string{filepath.Join(dir, "unison.log")}
		}
		backups := parsed.Overrides["backupdir"]
		if len(backups) == 0 || backups[len(backups)-1] == "" {
			backup := dir + "-backup"
			if err := os.Mkdir(backup, 0o700); err != nil {
				return err
			}
			testDirectories = append(testDirectories, backup)
			parsed.Overrides["backupdir"] = []string{backup}
		}
		return nil
	}}
	if _, interactive := early["i"]; interactive && len(parsed.Positionals) == 0 {
		s, err = session.LoadInteractive(ctx, stateDir, parsed.Overrides, os.Stdout, loadOptions)
	} else {
		s, err = session.Load(ctx, stateDir, parsed.Positionals, parsed.Overrides, loadOptions)
	}
	if err != nil {
		if logger.Started() {
			_ = logger.File("Error: " + err.Error() + "\n")
		}
		fmt.Fprintln(os.Stderr, "unison:", err)
		if _, ok := errors.AsType[*prefs.ProfileNotFoundError](err); ok {
			return 1 // uicommon.ml getProfile: missing profile exits 1
		}
		if _, ok := errors.AsType[*session.RootArgumentsError](err); ok {
			return 1
		}
		return 3
	}
	if s == nil {
		return 0
	}
	if values := early["dumparchives"]; len(values) > 0 {
		s.DumpArchives = values[len(values)-1] == "true"
	}
	if values := early["testserver"]; len(values) > 0 && values[len(values)-1] == "true" {
		s.TestServer = true
		return session.Run(ctx, s, os.Stdout, os.Stderr)
	}
	if runTests {
		return session.RunSelfTests(ctx, s, parsed.Overrides, os.Stdout, os.Stderr)
	}
	if s.Prof.Daemon || s.Prof.Repeat != "" {
		poll, err := daemon.ParseRepeat(s.Prof.Repeat)
		if err != nil {
			fmt.Fprintln(os.Stderr, "unison:", err)
			return 3
		}
		p := daemon.Params{
			Poll:    poll,
			Backend: s.Prof.WatchBackend,
			Rescan:  time.Duration(s.Prof.WatchScanInterval) * time.Second,
		}
		// Reuse configuration and interactive ignore state without
		// respawning the Pkl evaluator every cycle.
		mk := func() *session.Settings { return s }
		return daemon.Loop(ctx, p, mk, os.Stdout, os.Stderr)
	}
	return session.Run(ctx, s, os.Stdout, os.Stderr)
}

func printDoc(args []string) int {
	topic := "topics"
	if len(args) > 0 {
		topic = args[len(args)-1]
	}
	cli.Documentation(os.Stdout, topic)
	return 0
}
