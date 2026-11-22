package parity

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPRFProfileLoading(t *testing.T) {
	for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
		t.Run(engine.name, func(t *testing.T) {
			for _, tc := range []struct {
				name, file, input string
				args              []string
			}{
				{name: "default", file: "default.prf"},
				{name: "named", file: "job.prf", args: []string{"job"}},
				{name: "exact", file: "job.conf", args: []string{"job.conf"}},
				{name: "chooser", file: "job.prf", args: []string{"-i"}, input: "7\n"},
				{name: "invalid", file: "job.prf", args: []string{"job"}},
			} {
				t.Run(tc.name, func(t *testing.T) {
					base := t.TempDir()
					a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
					for _, dir := range []string{a, b, state} {
						must(t, os.Mkdir(dir, 0o700))
					}
					profile := fmt.Sprintf("\xef\xbb\xbf# profile\r\nroot = %s\r\ninclude roots\r\nsource extra\\ rules\r\ninclude? absent\r\n", a)
					profile += "key = 7\nlabel = Legacy profile\nbatch = false\nignore = Name *.skip\n"
					if tc.name == "invalid" {
						profile += "batch = yes\n"
					}
					must(t, os.WriteFile(filepath.Join(state, tc.file), []byte(profile), 0o600))
					must(t, os.WriteFile(filepath.Join(state, "roots.prf"), []byte("root = "+b+"\n"), 0o600))
					must(t, os.WriteFile(filepath.Join(state, "extra rules"), []byte("ignore = Name *.tmp\n"), 0o600))
					if tc.name == "chooser" {
						// Keep this include out of the chooser's profile listing.
						must(t, os.Rename(filepath.Join(state, "roots.prf"), filepath.Join(state, "roots")))
					}
					for _, name := range []string{"copy.txt", "only.tmp", "only.skip"} {
						must(t, os.WriteFile(filepath.Join(a, name), []byte(name), 0o600))
					}
					out, code := runCLI(t, engine.bin, state, append([]string{"-batch", "-dumbtty", "-color=false"}, tc.args...), tc.input)
					if tc.name == "invalid" {
						if code != 3 || !strings.Contains(out, "expects a boolean value") {
							t.Fatalf("exit %d, expected profile boolean error: %s", code, out)
						}
						checkFiles(t, []FileCheck{{Side: 2, Path: "copy.txt", Kind: "absent"}}, a, b, state)
						return
					}
					if code != 0 {
						t.Fatalf("exit %d: %s", code, out)
					}
					if tc.name == "chooser" && (!strings.Contains(out, "Legacy profile") || !strings.Contains(out, "Profile job selected")) {
						t.Fatalf("legacy profile missing from chooser: %s", out)
					}
					checkFiles(t, []FileCheck{
						{Side: 2, Path: "copy.txt", Kind: "file", Data: "copy.txt"},
						{Side: 2, Path: "only.tmp", Kind: "absent"},
						{Side: 2, Path: "only.skip", Kind: "absent"},
					}, a, b, state)
				})
			}
		})
	}
}
