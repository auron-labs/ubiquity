package parity

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHelpCommandOrdering(t *testing.T) {
	for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
		for _, tc := range []struct {
			name string
			args []string
			code int
			help bool
		}{
			{"bare", []string{"-help"}, 2, true},
			{"false", []string{"-help=false"}, 2, true},
			{"attached-invalid", []string{"-help=invalid"}, 2, true},
			{"before-error", []string{"-help", "-unknown-option"}, 2, true},
			{"after-version", []string{"-version", "-help"}, 2, true},
			{"after-doc", []string{"-doc", "topics", "-help"}, 2, true},
			{"value-not-option", []string{"-label", "-help", "-version"}, 0, false},
			{"unknown-usage", []string{"-usage"}, 2, true},
			{"unknown-before-help", []string{"-unknown-option", "-help"}, 2, true},
			{"unknown-double-help", []string{"--help"}, 2, true},
			{"unknown-double-version", []string{"--version"}, 2, true},
			{"unknown-end-marker", []string{"--"}, 2, true},
			{"unknown-bare-dash", []string{"-"}, 2, true},
			{"double-dash-value", []string{"-label", "--", "-version"}, 0, false},
		} {
			t.Run(tc.name+"/"+engine.name, func(t *testing.T) {
				base := t.TempDir()
				state := filepath.Join(base, "state")
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, engine.bin, tc.args...)
				cmd.Dir, cmd.Env = base, runEnvironment(state, tc.args)
				var stdout, stderr bytes.Buffer
				cmd.Stdout, cmd.Stderr = &stdout, &stderr
				code := 0
				if err := cmd.Run(); err != nil {
					exit := &exec.ExitError{}
					if errors.As(err, &exit) {
						code = exit.ExitCode()
					} else {
						t.Fatal(err)
					}
				}
				if ctx.Err() != nil {
					t.Fatal(ctx.Err())
				}
				out := stdout.String() + stderr.String()
				if code != tc.code || strings.Contains(out, "Usage:") != tc.help {
					t.Fatalf("exit=%d want %d, help=%t: %s", code, tc.code, tc.help, out)
				}
				if tc.help && !strings.Contains(out, "-ignore") {
					t.Fatalf("help omits public options: %s", out)
				}
				if tc.help && (!strings.Contains(stdout.String(), "Usage:") || strings.Contains(stderr.String(), "Usage:")) {
					t.Fatalf("usage output went to the wrong stream: stdout=%s stderr=%s", &stdout, &stderr)
				}
				if tc.help && !strings.HasPrefix(tc.name, "unknown-") && stderr.Len() != 0 {
					t.Fatalf("help emitted an error diagnostic: %s", &stderr)
				}
				if tc.name == "before-error" && strings.Contains(out, "unknown option") {
					t.Fatal("help did not stop before the later error")
				}
				if strings.HasPrefix(tc.name, "unknown-") && (!strings.Contains(stderr.String(), "unknown option") || !strings.Contains(stderr.String(), "`"+tc.args[0]+"'")) {
					t.Fatalf("unknown option spelling lost: %s", &stderr)
				}
				if _, err := os.Stat(state); !os.IsNotExist(err) {
					t.Fatalf("early command created state: %v", err)
				}
			})
		}
	}
}

func TestDocumentationTopics(t *testing.T) {
	for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
		for _, topic := range []string{"topics", "about", "people", "obtaining", "development", "copying", "ack", "upgrading", "tutorial", "basics", "failures", "running", "all", "not-a-topic"} {
			t.Run(topic+"/"+engine.name, func(t *testing.T) {
				base := t.TempDir()
				state := filepath.Join(base, "state")
				out, code := runWithEnvironment(t, engine.bin, base, state, []string{"-doc", topic}, nil)
				if code != 0 || strings.TrimSpace(out) == "" || strings.Contains(out, "not recognized") != (topic == "not-a-topic") {
					t.Fatalf("topic %s exit=%d: %s", topic, code, out)
				}
				if engine.name == "port" && topic == "all" {
					for _, want := range []string{"Pkl", "SQLite", "SHA-256", "Native profile schema", "-forcepartial", "-moves-experimental"} {
						if !strings.Contains(out, want) {
							t.Errorf("native manual missing %q", want)
						}
					}
				}
				if _, err := os.Stat(state); !os.IsNotExist(err) {
					t.Fatalf("documentation created state: %v", err)
				}
			})
		}
	}
}
