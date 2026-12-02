package parity

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTextDiffCommands(t *testing.T) {
	for _, l := range lanes {
		for _, mode := range []string{"current", "append", "older-newer"} {
			for _, engine := range engines(t) {
				t.Run(l.name+"/"+mode+"/"+engine.name, func(t *testing.T) {
					a, b, state := terminalFixture(t, engine.bin)
					name := "file 'quoted name"
					for _, root := range []string{a, b} {
						must(t, os.Rename(filepath.Join(root, "f"), filepath.Join(root, name)))
					}
					must(t, os.Chtimes(filepath.Join(a, name), time.Unix(2000, 0), time.Unix(2000, 0)))
					must(t, os.Chtimes(filepath.Join(b, name), time.Unix(1000, 0), time.Unix(1000, 0)))
					script := filepath.Join(state, "custom diff")
					must(t, os.WriteFile(script, []byte("#!/bin/sh\nset -eu\nprintf '%s\\n' \"$@\" > \"$0.args\"\nprintf 'DIFF_ONE:'\ncat \"$1\"\nprintf '\\nDIFF_TWO:'\ncat \"$2\"\nprintf '\\n'\nprintf 'DIFF_WARNING\\n' >&2\nexit 7\n"), 0o700))
					command := "'" + strings.ReplaceAll(script, "'", "'\\''") + "'"
					if mode == "current" {
						command += " CURRENT1 CURRENT2"
					}
					if mode == "older-newer" {
						command += " OLDER NEWER"
					}
					flags := []string{"-batch=false", "-ignorearchives", "-color=false", "-diff", command}
					output, code := l.runOne(t, engine, a, b, state, flags, "d\ng\n")
					if code != 1 {
						t.Fatalf("exit=%d want 1\n%s", code, output)
					}
					left, right := "left changed", "right changed differently"
					if mode == "older-newer" {
						left, right = right, left
					}
					for _, want := range []string{"DIFF_ONE:" + left, "DIFF_TWO:" + right, "Error Output:DIFF_WARNING", "Exited with status 7"} {
						if !strings.Contains(output, want) {
							t.Errorf("missing %q\n%s", want, output)
						}
					}
					args, err := os.ReadFile(script + ".args")
					must(t, err)
					if len(strings.Split(strings.TrimSuffix(string(args), "\n"), "\n")) != 2 {
						t.Errorf("diff arguments=%q", args)
					}
					checkFiles(t, []FileCheck{{Side: 1, Path: name, Kind: "file", Data: "left changed"}, {Side: 2, Path: name, Kind: "file", Data: "right changed differently"}}, a, b, state)
					for _, root := range []string{a, b} {
						entries, err := os.ReadDir(root)
						must(t, err)
						if len(entries) != 1 {
							t.Errorf("diff left temporary files in %s: %v", root, entries)
						}
					}
				})
			}
		}
	}
}

func TestTextDiffSignal(t *testing.T) {
	for _, engine := range engines(t) {
		t.Run(engine.name, func(t *testing.T) {
			a, b, state := terminalFixture(t, engine.bin)
			output, code := runOne(t, engine.bin, a, b, state, []string{"-batch=false", "-color=false", "-diff", "kill -TERM $$; : CURRENT1 CURRENT2"}, "d\ng\n")
			if code != 1 || !strings.Contains(output, "Killed by signal -11") {
				t.Fatalf("exit=%d\n%s", code, output)
			}
			checkFiles(t, []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "left changed"}, {Side: 2, Path: "f", Kind: "file", Data: "right changed differently"}}, a, b, state)
		})
	}
}
