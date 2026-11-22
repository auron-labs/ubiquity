package parity

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type ignoreCase struct{ name, key, target, commands string }

var ignoreCases = []ignoreCase{
	{"path", "I", "00-current.conf", ""},
	{"name", "N", "00-current.conf", ""},
	{"extension", "E", "00-current.conf", ""},
	{"no-extension", "E", "00-noext", ""},
	{"dot-extension", "E", ".cache", ""},
	{"dot-extension-choice", "E", ".cache", "E>g"},
	{"trailing-dot", "E", "00-current.", ""},
	{"path-metacharacters", "I", `00-*?[{a,b}\->x.conf`, ""},
	{"name-metacharacters", "N", `00-*?[{a,b}\->x.conf`, ""},
	{"invalid-bytes", "I", "00-invalid-\xff.conf", ""},
	{"selector-current", "I", "00-current.conf", "CIg"},
	{"previous-items", "N", "00-a/same", ">Ng"},
	{"multiple-rules", "I", "00-current.conf", "IEg"},
	{"ignorenot", "I", "00-current.conf", ""},
	{"ignorenot-choice", "I", "00-current.conf", "I>g"},
	{"save-failure", "I", "00-current.conf", ""},
	{"save-failure-eof", "I", "00-current.conf", ""},
	{"readonly-profile", "I", "00-current.conf", ""},
	{"readonly-directory", "I", "00-current.conf", ""},
	{"symlink-profile", "I", "00-current.conf", ""},
	{"hardlink-profile", "I", "00-current.conf", ""},
	{"named-profile", "I", "00-current.conf", ""},
	{"extensionless-profile", "I", "00-current.conf", ""},
	{"new-destination", "I", "00-current.conf", ""},
	{"existing-destination", "I", "00-current.conf", ""},
	{"profile-destination", "I", "00-current.conf", ""},
	{"absolute-destination", "I", "00-current.conf", ""},
}

func TestPermanentIgnoreCommands(t *testing.T) {
	for _, remote := range []bool{false, true} {
		transport := "local"
		if remote {
			transport = "ssh"
			if !sshAvail() {
				t.Fatal("ignore parity requires SSH")
			}
		}
		for _, tc := range ignoreCases {
			for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
				t.Run(transport+"/"+tc.name+"/"+engine.name, func(t *testing.T) {
					base := t.TempDir()
					a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
					for _, dir := range []string{a, b, state} {
						must(t, os.MkdirAll(dir, 0o700))
					}
					defer func() { _ = os.Chmod(state, 0o700) }()
					names := []string{tc.target, "10-next.conf", "d/" + path.Base(tc.target), "d/.hidden.conf", "z-keep"}
					if tc.name == "previous-items" {
						names = append(names, "10-b/same")
					}
					if strings.HasPrefix(tc.name, "dot-extension") {
						names = append(names, ".other.cache", "20-file.cache")
					}
					if tc.name == "trailing-dot" {
						names = append(names, "20-file.")
					}
					for _, root := range []string{a, b} {
						for _, name := range names {
							applyOp(t, root, FileOp{Op: "write", Path: name, Data: "base"})
						}
					}
					fixture := &ProfileFixture{Reference: "# preserved original\nignore = Path never\n", Port: "// preserved original\nlocal original = \"Path never\"\nignore = new Listing { original }\n"}
					if tc.name == "profile-destination" {
						fixture.Reference += "addprefsto = alternate\n"
						fixture.Port += "addprefsto = \"alternate\"\n"
					}
					prepareProfiles(t, fixture, a, b, state)
					uri := b
					if remote {
						uri = "ssh://localhost" + b
						if engine.name == "reference" {
							uri = "ssh://localhost//" + b
						}
					}
					var output string
					var code int
					if remote {
						output, code = runOneSSH(t, engine.bin, a, uri, state, engine.bin, nil)
					} else {
						output, code = runOne(t, engine.bin, a, b, state, nil)
					}
					if code != 0 {
						t.Fatalf("seed=%d\n%s", code, output)
					}
					ext := ".pkl"
					if engine.name == "reference" {
						ext = ".prf"
					}
					profile := "default"
					selectedPath := filepath.Join(state, profile+ext)
					original, err := os.ReadFile(selectedPath)
					must(t, err)
					if tc.name == "named-profile" || tc.name == "extensionless-profile" {
						profile = "chosen"
						selectedPath = filepath.Join(state, profile+ext)
						if tc.name == "extensionless-profile" {
							profile, selectedPath = "chosen-config", filepath.Join(state, "chosen-config")
						}
						must(t, os.Rename(filepath.Join(state, "default"+ext), selectedPath))
					}
					if tc.name == "symlink-profile" || tc.name == "hardlink-profile" {
						realPath := filepath.Join(state, ".unison.original-profile")
						must(t, os.Rename(selectedPath, realPath))
						create := os.Link
						if tc.name == "symlink-profile" {
							create = os.Symlink
						}
						must(t, create(realPath, selectedPath))
					}
					if tc.name == "readonly-directory" {
						dir := filepath.Join(state, "read-only")
						must(t, os.Mkdir(dir, 0o700))
						profile = "read-only/chosen"
						to := filepath.Join(state, profile+ext)
						must(t, os.Rename(selectedPath, to))
						selectedPath = to
						defer func() { _ = os.Chmod(dir, 0o700) }()
					}
					before, err := os.Stat(selectedPath)
					must(t, err)
					flags := []string{"-color=false"}
					savedProfile, savedPath := profile, selectedPath
					if strings.Contains(tc.name, "destination") {
						savedProfile, savedPath = "alternate", filepath.Join(state, "alternate"+ext)
						if tc.name == "absolute-destination" {
							savedProfile = filepath.Join(state, "alternate")
						}
						if tc.name != "new-destination" {
							must(t, os.WriteFile(savedPath, original, 0o600))
						}
						if tc.name != "profile-destination" {
							flags = append(flags, "-addprefsto", savedProfile)
						}
					}
					failedSave := strings.HasPrefix(tc.name, "save-failure") || tc.name == "readonly-profile" || tc.name == "absolute-destination"
					if strings.HasPrefix(tc.name, "save-failure") {
						flags = append(flags, "-addprefsto", "missing/target")
					}
					if tc.name == "readonly-profile" {
						must(t, os.Chmod(selectedPath, 0o400))
						defer func() { _ = os.Chmod(selectedPath, 0o600) }()
					}
					if tc.name == "readonly-directory" {
						must(t, os.Chmod(filepath.Dir(selectedPath), 0o500))
					}
					if strings.HasPrefix(tc.name, "ignorenot") {
						flags = append(flags, "-ignorenot", "Path {"+tc.target+"}")
					}
					for _, name := range names {
						applyOp(t, a, FileOp{Op: "write", Path: name, Data: "left"})
						applyOp(t, b, FileOp{Op: "write", Path: name, Data: "right"})
					}
					run := func(selected string, extra []string, input ...string) (string, int) {
						args := []string{selected, a, uri, "-batch", "-ui", "text", "-dumbtty", "-color=false"}
						if remote {
							args = append(args, "-servercmd", filepath.Join(state, "remote-server"), "-sshargs", "-o BatchMode=yes -o ConnectTimeout=5")
						}
						return runCLI(t, engine.bin, state, append(args, extra...), input...)
					}
					keys := tc.commands
					if keys == "" {
						keys = tc.key + "g"
					}
					input := strings.Join(strings.Split(keys, ""), "\n") + "\n"
					if failedSave {
						input = tc.key + "\n\ng\n"
					}
					aborted := tc.name == "save-failure-eof"
					if aborted {
						input = "I\n"
					}
					output, code = run(profile, append(append([]string{}, flags...), "-batch=false"), input)
					choseCurrent := strings.HasSuffix(tc.name, "-choice")
					wantCode := 1
					if choseCurrent {
						wantCode = 2
					}
					if aborted {
						wantCode = 3
					}
					if code != wantCode {
						t.Fatalf("interactive=%d want %d\n%s", code, wantCode, output)
					}
					if !aborted && !strings.Contains(output, "Permanently ignoring") {
						t.Fatalf("ignore action missing\n%s", output)
					}
					if failedSave && !strings.Contains(output, "Could not write preferences file") {
						t.Fatalf("save failure missing\n%s", output)
					}
					var ignored []string
					for _, name := range names {
						match := name == tc.target
						if tc.key == "N" {
							match = path.Base(name) == path.Base(tc.target)
						}
						if tc.key == "E" {
							ext := path.Ext(tc.target)
							match = path.Base(name) == path.Base(tc.target)
							if ext != "" {
								match = strings.HasSuffix(path.Base(name), ext) && len(path.Base(name)) > len(ext)
							}
						}
						if tc.name == "multiple-rules" {
							match = strings.HasSuffix(name, ".conf")
						}
						if strings.HasPrefix(tc.name, "ignorenot") {
							match = false
						}
						if match {
							ignored = append(ignored, name)
						}
					}
					skipped := len(names) - len(ignored)
					if !slices.Contains(ignored, tc.target) && tc.name != "previous-items" {
						skipped++
					}
					if choseCurrent {
						skipped -= 2
					}
					if !aborted && !strings.Contains(output, strconv.Itoa(skipped)+" skipped") {
						t.Errorf("ignored rows counted as skipped, want %d\n%s", skipped, output)
					}
					for _, name := range names {
						right := "right"
						if choseCurrent && name == tc.target {
							right = "left"
						}
						checkFiles(t, []FileCheck{{Side: 1, Path: name, Kind: "file", Data: "left"}, {Side: 2, Path: name, Kind: "file", Data: right}}, a, b, state)
					}
					must(t, os.Chmod(state, 0o700))
					if tc.name == "readonly-directory" {
						must(t, os.Chmod(filepath.Dir(selectedPath), 0o700))
					}
					if tc.name == "readonly-profile" {
						must(t, os.Chmod(selectedPath, 0o600))
					}
					if failedSave {
						ignored = nil
						savedProfile, savedPath = profile, selectedPath
					}
					after, err := os.Stat(selectedPath)
					must(t, err)
					if !os.SameFile(before, after) {
						t.Error("profile inode replaced")
					}
					if !failedSave {
						data, err := os.ReadFile(savedPath)
						must(t, err)
						if tc.name != "new-destination" && !strings.HasPrefix(string(data), string(original)) {
							t.Error("original profile source rewritten")
						}
					}
					retryFlags := []string{"-force", a}
					if strings.HasPrefix(tc.name, "ignorenot") {
						retryFlags = append(retryFlags, "-ignorenot", "Path {"+tc.target+"}")
					}
					output, code = run(savedProfile, retryFlags)
					if code != 0 {
						t.Fatalf("retry=%d\n%s", code, output)
					}
					for _, name := range names {
						right := "left"
						if slices.Contains(ignored, name) {
							right = "right"
						}
						checkFiles(t, []FileCheck{{Side: 1, Path: name, Kind: "file", Data: "left"}, {Side: 2, Path: name, Kind: "file", Data: right}}, a, b, state)
					}
					must(t, os.WriteFile(savedPath, original, 0o600))
					output, code = run(savedProfile, nil)
					want := 0
					if len(ignored) > 0 {
						want = 1
					}
					if code != want {
						t.Fatalf("unignore retry=%d want %d\n%s", code, want, output)
					}
					for _, name := range ignored {
						if !slices.Contains(decisions(output), "<-?-> "+name) {
							t.Errorf("ignored archive version advanced for %q\n%s", name, output)
						}
					}
				})
			}
		}
	}
}

func TestTerminalPermanentIgnore(t *testing.T) {
	for _, dumb := range []string{"true", "false"} {
		for _, key := range []string{"I", "E", "N", "save-failure"} {
			for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
				t.Run(dumb+"/"+key+"/"+engine.name, func(t *testing.T) {
					a, b, state := terminalFixture(t, engine.bin)
					applyOp(t, a, FileOp{Op: "write", Path: "d/f", Data: "planned directory contents"})
					s := newTerminal(t)
					t.Cleanup(func() {
						if t.Failed() {
							t.Logf("terminal: %s", s.command("text", "--full"))
						}
					})
					args := []string{a, b, "-ui", "text", "-dumbtty=" + dumb, "-color=false"}
					if key == "save-failure" {
						args = append(args, "-addprefsto", "missing/target")
					}
					s.run(engine.bin, state, args...)
					s.wait(`\[\]`)
					command := key
					if key == "save-failure" {
						command = "I"
					}
					if dumb == "true" {
						command += "\n"
					}
					s.command("write", command)
					if key == "save-failure" {
						s.wait("Press return to continue")
						s.command("write", "\r")
					}
					s.wait("Permanently ignoring")
					command = "g"
					if dumb == "true" {
						command += "\n"
					}
					s.command("write", command)
					s.wait("Synchronization complete")
					s.command("wait", "exit", "--timeout", "3000")
					checkFiles(t, []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "left changed"}, {Side: 2, Path: "f", Kind: "file", Data: "right changed differently"}, {Side: 2, Path: "d/f", Kind: "file", Data: "planned directory contents"}}, a, b, state)
					out, code := runOne(t, engine.bin, a, b, state, []string{"-force", a})
					if code != 0 {
						t.Fatalf("retry=%d\n%s", code, out)
					}
					right := "right changed differently"
					if key == "save-failure" {
						right = "left changed"
					}
					checkFiles(t, []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: right}}, a, b, state)
				})
			}
		}
	}
}

func TestPermanentIgnoreFileRoot(t *testing.T) {
	for _, remote := range []bool{false, true} {
		transport := "local"
		if remote {
			transport = "ssh"
			if !sshAvail() {
				t.Fatal("file-root ignore parity requires SSH")
			}
		}
		for _, key := range []string{"I", "E", "N"} {
			for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
				t.Run(transport+"/"+key+"/"+engine.name, func(t *testing.T) {
					base := t.TempDir()
					a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
					must(t, os.Mkdir(state, 0o700))
					must(t, os.WriteFile(a, []byte("original"), 0o600))
					must(t, os.WriteFile(b, []byte("original"), 0o600))
					uri := b
					if remote {
						uri = "ssh://localhost" + b
						if engine.name == "reference" {
							uri = "ssh://localhost//" + b
						}
					}
					run := func(flags []string, input ...string) (string, int) {
						if remote {
							return runOneSSH(t, engine.bin, a, uri, state, engine.bin, flags, input...)
						}
						return runOne(t, engine.bin, a, b, state, flags, input...)
					}
					if out, code := run(nil); code != 0 {
						t.Fatalf("seed=%d\n%s", code, out)
					}
					must(t, os.WriteFile(a, []byte("left change"), 0o600))
					must(t, os.WriteFile(b, []byte("right change"), 0o600))
					out, code := run([]string{"-batch=false"}, key+"\n")
					want := 3
					if key == "I" {
						want = 0
					}
					if code != want {
						t.Fatalf("interactive=%d want %d\n%s", code, want, out)
					}
					left, err := os.ReadFile(a)
					must(t, err)
					right, err := os.ReadFile(b)
					must(t, err)
					if string(left) != "left change" || string(right) != "right change" {
						t.Fatal("ignore changed file roots")
					}
					if key == "I" {
						if out, code := run([]string{"-force", a}); code != 0 {
							t.Fatalf("retry=%d\n%s", code, out)
						}
						right, err = os.ReadFile(b)
						must(t, err)
						if string(right) != "right change" {
							t.Fatal("ignored file root was propagated on restart")
						}
					}
				})
			}
		}
	}
}

func TestIgnoredEmptyRootScope(t *testing.T) {
	for _, tc := range []struct {
		name   string
		flags  []string
		rescue bool
	}{
		{"path", []string{"-ignore", "Path {}"}, false},
		{"name-star", []string{"-ignore", "Name *", "-ignorenot", "Path keep"}, false},
		{"rescued-root", []string{"-ignore", "Name *", "-ignorenot", "Path {}", "-ignorenot", "Path keep"}, true},
	} {
		for _, remote := range []bool{false, true} {
			transport := "local"
			if remote {
				transport = "ssh"
			}
			t.Run(transport+"/"+tc.name, func(t *testing.T) {
				keep := "base"
				if tc.rescue {
					keep = "left keep"
				}
				s := Scenario{Name: tc.name, Init: []FileOp{{Op: "write", Path: "f", Data: "base"}, {Op: "write", Path: "keep", Data: "base"}}, Steps: []Step{
					{Name: "establish", Expect: Expect{Code: 0}},
					{Name: "ignored root", Flags: tc.flags, Ops: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "left f"}, {Op: "write", Side: 1, Path: "keep", Data: "left keep"}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "base"}, {Side: 2, Path: "keep", Kind: "file", Data: keep}}},
					{Name: "unignore preserves history", Ops: []FileOp{{Op: "write", Side: 2, Path: "f", Data: "right f"}}, Expect: Expect{Code: 1}, OutputChecks: []OutputCheck{{Pattern: `<-\?->.*f`}}},
				}}
				if remote {
					RunSSH(t, s)
				} else {
					Run(t, s)
				}
			})
		}
	}
}
