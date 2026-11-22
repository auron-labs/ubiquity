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

func TestPreferenceDocumentationCommands(t *testing.T) {
	for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
		for _, tc := range []struct {
			name, kind string
			args       []string
		}{
			{"tex", "tex", []string{"-prefsdocs"}},
			{"tex-false-presence", "tex", []string{"-prefsdocs=false"}},
			{"man-short", "short", []string{"-prefsman", "short"}},
			{"man-full", "full", []string{"-prefsman", "full"}},
			{"last-man-format-wins", "full", []string{"-prefsman", "short", "-prefsman", "full"}},
			{"unknown-format", "empty", []string{"-prefsman", "unknown"}},
			{"empty-format", "empty", []string{"-prefsman", ""}},
			{"literal-dash-format", "empty", []string{"-prefsman", "--"}},
			{"tex-is-not-a-man-format", "empty", []string{"-prefsman", "tex"}},
			{"tex-before-man", "tex", []string{"-prefsman", "short", "-prefsdocs"}},
			{"tex-before-doc", "tex", []string{"-doc", "about", "-prefsdocs"}},
			{"man-before-doc", "short", []string{"-doc", "about", "-prefsman", "short"}},
			{"version-before-docs", "version", []string{"-prefsdocs", "-version"}},
			{"before-profile-loading", "full", []string{"missing-profile", "-prefsman", "full"}},
			{"last-doc-topic-wins", "topic", []string{"-doc", "not-a-topic", "-doc", "about"}},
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
				if code != 0 {
					t.Fatalf("early preference documentation exit %d: %s", code, out)
				}
				if tc.kind == "tex" && stdout.Len() != 0 || tc.kind != "tex" && stderr.Len() != 0 {
					t.Fatalf("documentation used wrong stream: stdout=%s stderr=%s", &stdout, &stderr)
				}
				switch tc.kind {
				case "empty":
					if out != "" {
						t.Fatalf("unknown format produced output: %s", out)
					}
				case "version":
					if !strings.Contains(out, "version") || strings.Contains(out, "ignore") {
						t.Fatalf("version precedence lost: %s", out)
					}
				case "topic":
					if strings.TrimSpace(out) == "" || strings.Contains(out, "not recognized") {
						t.Fatalf("last documentation topic did not win: %s", out)
					}
				default:
					if !strings.Contains(out, "ignore") || !strings.Contains(out, "backup") {
						t.Fatalf("preference documentation omits basic fields: %s", out)
					}
					if engine.name == "port" {
						if tc.kind == "tex" && !strings.HasPrefix(out, "\\begin{verbatim}\n") || tc.kind != "tex" && !strings.HasPrefix(out, ".Bd -literal\n") {
							t.Fatal("native output is not the requested documentation format")
						}
						if strings.Contains(out, "roots: Listing") != (tc.kind != "short") {
							t.Fatal("native short/full schema selection is incorrect")
						}
					}
				}
				if _, err := os.Lstat(state); !os.IsNotExist(err) {
					t.Fatalf("documentation command created state: %v", err)
				}
			})
		}
	}
}

func TestLastUIOptionWins(t *testing.T) {
	for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
		t.Run(engine.name, func(t *testing.T) {
			base := t.TempDir()
			a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
			for _, dir := range []string{a, b} {
				must(t, os.Mkdir(dir, 0o700))
			}
			must(t, os.WriteFile(filepath.Join(a, "f"), []byte("copied"), 0o600))
			out, code := runWithEnvironment(t, engine.bin, base, state, []string{a, b, "-batch", "-ui", "graphic", "-ui", "text", "-log=false"}, nil)
			if code != 0 {
				t.Fatalf("earlier UI option overrode text: %d %s", code, out)
			}
			checkFiles(t, []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "copied"}, {Side: 2, Path: "f", Kind: "file", Data: "copied"}}, a, b, state)
		})
	}
}
