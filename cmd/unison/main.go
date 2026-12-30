// unison is a Go port of the Unison file synchronizer
// (github.com/bcpierce00/unison v2.53.8). See docs/CONTRACTS.md.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/getsentry/sentry-go"

	"github.com/aaronflorey/unison-rs/internal/cli"
	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/daemon"
	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/selftest"
	"github.com/aaronflorey/unison-rs/internal/server"
	"github.com/aaronflorey/unison-rs/internal/session"
	"github.com/aaronflorey/unison-rs/internal/trace"
	"github.com/aaronflorey/unison-rs/internal/version"
)

func main() {
	// With SENTRY_DSN unset the client is disabled and nothing is sent.
	if err := sentry.Init(sentry.ClientOptions{Release: "unison-rs@" + version.Full}); err != nil {
		fmt.Fprintln(os.Stderr, "unison: sentry:", err)
	}
	code := func() int {
		defer func() {
			if r := recover(); r != nil {
				sentry.CurrentHub().Recover(r)
				sentry.Flush(2 * time.Second)
				panic(r)
			}
		}()
		return run()
	}()
	sentry.Flush(2 * time.Second)
	os.Exit(code)
}

func run() int {
	// Source initializes its state-directory value before parsing options.
	// On Unix, an absent HOME is fatal unless UNISON is present (even empty).
	if _, stateSet := os.LookupEnv("UNISON"); !stateSet && runtime.GOOS != "windows" {
		if _, homeSet := os.LookupEnv("HOME"); !homeSet {
			fmt.Fprintln(os.Stderr, "unison: Environment variable HOME not found")
			return core.ExitFailed
		}
	}
	parsed, err := cli.Parse(os.Args[1:])
	if err != nil {
		if ae, ok := errors.AsType[*cli.ArgError](err); ok {
			fmt.Fprintf(os.Stderr, "%s: %s.\n", os.Args[0], ae.Msg)
		}
		cli.Help(os.Stdout)
		return core.ExitFailed
	}
	if parsed.PrintEarly(os.Stdout, os.Stderr) {
		return core.ExitPerfect
	}
	early := parsed.Early
	stateDir := core.StateDir()
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, "unison: creating state directory:", err)
		if _, serverMode := early["server"]; serverMode {
			return core.ExitSkippy // main.ml server startup uses catch_all, unlike normal UI startup
		}
		return core.ExitFatal
	}
	if _, ok := early["server"]; ok {
		// remote.ml beAServer: the server works from the home directory,
		// which is what makes a relative ssh:// root home-relative.
		if home, ok := os.LookupEnv("HOME"); !ok {
			fmt.Fprintln(os.Stderr, "Environment variable HOME unbound: executing server in current directory")
		} else if err := os.Chdir(home); err != nil {
			fmt.Fprintf(os.Stderr, "Unison server failed: Error in changing working directory:\n%s: %v\n", home, errors.Unwrap(err))
			return core.ExitSkippy
		}
		return server.Run(os.Stdin, os.Stdout, os.Stderr)
	}
	if _, ok := early["socket"]; ok {
		fmt.Fprintln(os.Stderr, "unison: socket server mode is not supported (use ssh:// roots)")
		return core.ExitSkippy
	}
	if ui := early["ui"]; len(ui) > 0 {
		switch ui[len(ui)-1] {
		case "text":
		case "graphic":
			fmt.Fprintf(os.Stderr, "This Unison binary only provides the text GUI...\n%s\n", cli.ShortUsage())
			return core.ExitSkippy
		default:
			cli.Help(os.Stdout)
			return core.ExitSkippy
		}
	}

	// SIGINT/SIGTERM cancel the context, which stops the run without starting
	// further transfers. Default handling then returns, so a second signal
	// kills a process that is still blocked.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop)
	logger := trace.New(stateDir, os.Stderr)
	defer logger.Close()
	ctx = trace.WithLogger(ctx, logger)
	var s *session.Settings
	testValues, testPresent := early["selftest"]
	runTests := len(testValues) > 0 && testValues[len(testValues)-1] == "true"
	var fixtures selftest.Fixtures
	defer fixtures.Remove()
	// Profile loading reads source/include files once the profile itself has
	// been read; the self-tests start from the expanded overrides.
	var expanded prefs.CliOverrides
	loadOptions := prefs.LoadOptions{IgnoreProfile: testPresent, PrepareOverrides: func() (prefs.CliOverrides, error) {
		overrides, err := parsed.ExpandFiles(stateDir)
		if err != nil {
			return nil, err
		}
		if runTests {
			if err := fixtures.Provide(overrides, len(parsed.Positionals)); err != nil {
				return nil, err
			}
		}
		expanded = overrides
		return overrides, nil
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
		if nf, ok := errors.AsType[*prefs.ProfileNotFoundError](err); ok {
			fmt.Fprintf(os.Stderr, "%s\n\nProfile '%s' does not exist (looking for file %s)\n", cli.ShortUsage(), nf.Profile, nf.Path)
			return core.ExitSkippy // uicommon.ml getProfile: missing profile exits 1
		}
		if roots, ok := errors.AsType[*session.RootArgumentsError](err); ok {
			fmt.Fprintln(os.Stderr, cli.ShortUsage())
			if roots.Message != "" {
				fmt.Fprintf(os.Stderr, "\n%s\n", roots.Message)
			}
			return core.ExitSkippy
		}
		fmt.Fprintln(os.Stderr, "unison:", err)
		return core.ExitFatal
	}
	if s == nil {
		return core.ExitPerfect
	}
	if values := early["dumparchives"]; len(values) > 0 {
		s.DumpArchives = values[len(values)-1] == "true"
	}
	if values := early["testserver"]; len(values) > 0 && values[len(values)-1] == "true" {
		s.TestServer = true
		return session.Run(ctx, s, os.Stdout, os.Stderr)
	}
	if runTests {
		return selftest.Run(ctx, s, expanded, os.Stdout, os.Stderr)
	}
	if s.Prof.Daemon || s.Prof.Repeat != "" {
		poll, err := daemon.ParseRepeat(s.Prof.Repeat)
		if err != nil {
			fmt.Fprintln(os.Stderr, "unison:", err)
			return core.ExitFatal
		}
		p := daemon.Params{
			Poll:    poll,
			Backend: s.Prof.WatchBackend,
			Rescan:  time.Duration(s.Prof.WatchScanInterval) * time.Second,
		}
		return daemon.Loop(ctx, p, s, os.Stdout, os.Stderr)
	}
	return session.Run(ctx, s, os.Stdout, os.Stderr)
}
