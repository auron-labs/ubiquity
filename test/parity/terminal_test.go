package parity

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type terminal struct {
	t    *testing.T
	name string
	env  []string
}

func newTerminal(t *testing.T) *terminal {
	t.Helper()
	if _, err := exec.LookPath("tui-test"); err != nil {
		t.Fatal("terminal parity requires tui-test (included in the Docker runner)")
	}
	dir, err := os.MkdirTemp("", "unison-tty-") //nolint:usetesting // external tui-test tool keeps socket/config paths under XDG dirs; keep them short
	must(t, err)
	env := []string{}
	for _, value := range os.Environ() {
		if !strings.HasPrefix(value, "NO_COLOR=") {
			env = append(env, value)
		}
	}
	s := &terminal{t: t, name: fmt.Sprintf("unison-%d-%d", os.Getpid(), time.Now().UnixNano()), env: append(env, "XDG_RUNTIME_DIR="+dir, "XDG_CACHE_HOME="+dir, "XDG_CONFIG_HOME="+dir)}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "tui-test", "--session", s.name, "close")
		cmd.Env = s.env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("close terminal: %v\n%s", err, out)
		}
		must(t, os.RemoveAll(dir))
	})
	return s
}

func (s *terminal) command(args ...string) json.RawMessage {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "tui-test", append([]string{"--json", "--session", s.name}, args...)...)
	cmd.Env = s.env
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		s.t.Fatalf("terminal %s: %v\n%s", args[0], err, out)
	}
	var result struct {
		OK   bool            `json:"ok"`
		Data json.RawMessage `json:"data"`
	}
	must(s.t, json.Unmarshal(out, &result))
	if !result.OK {
		s.t.Fatalf("terminal %s: %s", args[0], out)
	}
	return result.Data
}

func (s *terminal) run(bin, state string, args ...string) {
	s.command(append([]string{"run", "--cols", "100", "--rows", "40", "--cwd", state, "--env", "UNISON=" + state, "--env", "UNISONBACKUPDIR=" + filepath.Join(state, "backup"), "--env", "UNISONLOCALHOSTNAME=parity", "--env", "TERM=xterm-256color", "--env", "PAGER=cat", bin}, args...)...)
}

func (s *terminal) wait(pattern string) {
	s.command("expect", "text", pattern, "--regex", "--full", "--timeout", "3000")
}

func terminalFixture(t *testing.T, bin string) (a, b, state string) {
	t.Helper()
	base := t.TempDir()
	a, b, state = filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
	for _, dir := range []string{a, b, state} {
		must(t, os.MkdirAll(dir, 0o700))
	}
	applyOp(t, a, FileOp{Op: "write", Path: "f", Data: "original"})
	applyOp(t, b, FileOp{Op: "write", Path: "f", Data: "original"})
	if out, code := runOne(t, bin, a, b, state, nil); code != 0 {
		t.Fatalf("seed terminal archives exit=%d\n%s", code, out)
	}
	applyOp(t, a, FileOp{Op: "write", Path: "f", Data: "left changed"})
	applyOp(t, b, FileOp{Op: "write", Path: "f", Data: "right changed differently"})
	return
}

func (s *terminal) coloredDecisionCells() int {
	var screen struct {
		Cells []struct {
			Char string `json:"char"`
			FG   any    `json:"fg"`
		} `json:"cells"`
	}
	must(s.t, json.Unmarshal(s.command("cells", "0", "0", "100", "40"), &screen))
	count := 0
	for _, cell := range screen.Cells {
		if strings.ContainsAny(cell.Char, "<>=?-") && cell.FG != "default" {
			count++
		}
	}
	return count
}

func TestTerminalColors(t *testing.T) {
	for _, dumb := range []string{"true", "false"} {
		for _, color := range []string{"true", "false", "default"} {
			for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
				t.Run("dumbtty-"+dumb+"-color-"+color+"/"+engine.name, func(t *testing.T) {
					a, b, state := terminalFixture(t, engine.bin)
					s := newTerminal(t)
					s.run(engine.bin, state, a, b, "-ui", "text", "-dumbtty="+dumb, "-color="+color)
					s.wait(`\[\]|Proceed with propagating updates`)
					colored := s.coloredDecisionCells()
					want := color == "true" || color == "default" && dumb == "false"
					if (colored > 0) != want {
						t.Errorf("colored decision cells=%d want color=%v", colored, want)
					}
				})
			}
		}
	}
}

func TestTerminalColorEnvironment(t *testing.T) {
	for _, env := range []string{"NO_COLOR=", "TERM=dumb"} {
		for _, color := range []string{"default", "true"} {
			for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
				t.Run(env+"/"+color+"/"+engine.name, func(t *testing.T) {
					a, b, state := terminalFixture(t, engine.bin)
					s := newTerminal(t)
					s.command("run", "--cols", "100", "--rows", "40", "--cwd", state, "--env", "UNISON="+state, "--env", "UNISONLOCALHOSTNAME=parity", "--env", "TERM=xterm-256color", "--env", env, engine.bin, a, b, "-ui", "text", "-dumbtty=false", "-color="+color)
					s.wait(`\[\]`)
					if (s.coloredDecisionCells() > 0) != (color == "true") {
						t.Errorf("color=%s with %s did not match explicit/automatic preference", color, env)
					}
				})
			}
		}
	}
}

func TestTerminalDiff(t *testing.T) {
	for _, dumb := range []string{"true", "false"} {
		for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
			t.Run("dumbtty-"+dumb+"/"+engine.name, func(t *testing.T) {
				a, b, state := terminalFixture(t, engine.bin)
				diff := filepath.Join(state, "custom-diff")
				must(t, os.WriteFile(diff, []byte("#!/bin/sh\nset -eu\nprintf '%s\\n' \"$@\" > \"$0.args\"\nprintf 'PARITY_CUSTOM_DIFF\\n'\n"), 0o700))
				s := newTerminal(t)
				s.run(engine.bin, state, a, b, "-ui", "text", "-dumbtty="+dumb, "-diff", diff+" CURRENT1 CURRENT2")
				s.wait(`\[\]|Proceed with propagating updates`)
				key := "d"
				if dumb == "true" {
					key += "\n"
				}
				s.command("write", key)
				s.wait("PARITY_CUSTOM_DIFF")
				args, err := os.ReadFile(diff + ".args")
				must(t, err)
				paths := strings.Split(strings.TrimSpace(string(args)), "\n")
				if len(paths) != 2 {
					t.Fatalf("diff arguments=%q want two files", paths)
				}
				contents := map[string]bool{}
				for _, path := range paths {
					data, err := os.ReadFile(path)
					must(t, err)
					contents[string(data)] = true
				}
				if !contents["left changed"] || !contents["right changed differently"] {
					t.Errorf("diff did not receive both current versions: %v", contents)
				}
			})
		}
	}
}

func TestTerminalSettingsRestored(t *testing.T) {
	for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
		t.Run(engine.name, func(t *testing.T) {
			a, b, state := terminalFixture(t, engine.bin)
			wrapper := filepath.Join(state, "check-terminal")
			must(t, os.WriteFile(wrapper, []byte("#!/bin/sh\nold=$(stty -g)\n\"$@\"\nresult=$?\nnew=$(stty -g)\nif [ \"$old\" = \"$new\" ]; then printf 'TERMINAL_RESTORED\\n'; else printf 'TERMINAL_CHANGED\\n'; fi\nexit \"$result\"\n"), 0o700))
			s := newTerminal(t)
			s.run(wrapper, state, engine.bin, a, b, "-ui", "text", "-dumbtty=false", "-color=false")
			s.wait(`\[\]`)
			s.command("write", "q")
			s.wait("TERMINAL_RESTORED")
			checkFiles(t, []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "left changed"}, {Side: 2, Path: "f", Kind: "file", Data: "right changed differently"}}, a, b, state)
		})
	}
}

func TestTerminalDiffCurrentEdits(t *testing.T) {
	for _, dumb := range []string{"true", "false"} {
		for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
			t.Run(dumb+"/"+engine.name, func(t *testing.T) {
				a, b, state := terminalFixture(t, engine.bin)
				diff := filepath.Join(state, "current-diff")
				must(t, os.WriteFile(diff, []byte("#!/bin/sh\nprintf 'DIFF_CURRENT:'\ncat \"$1\"\nprintf '\\n'\n"), 0o700))
				s := newTerminal(t)
				s.run(engine.bin, state, a, b, "-ui", "text", "-dumbtty="+dumb, "-color=false", "-diff", diff+" CURRENT1 CURRENT2")
				s.wait(`\[\]`)
				applyOp(t, a, FileOp{Op: "write", Path: "f", Data: "edited while reviewing"})
				key := "d"
				if dumb == "true" {
					key += "\n"
				}
				s.command("write", key)
				s.wait("DIFF_CURRENT:edited while reviewing")
				checkFiles(t, []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "edited while reviewing"}, {Side: 2, Path: "f", Kind: "file", Data: "right changed differently"}}, a, b, state)
			})
		}
	}
}

func TestTerminalDirectionSelection(t *testing.T) {
	for _, dumb := range []string{"true", "false"} {
		for _, action := range []string{"left", "right", "review", "skip"} {
			for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
				t.Run(dumb+"/"+action+"/"+engine.name, func(t *testing.T) {
					a, b, state := terminalFixture(t, engine.bin)
					s := newTerminal(t)
					s.run(engine.bin, state, a, b, "-ui", "text", "-dumbtty="+dumb, "-color=false")
					s.wait(`\[\]`)
					write := func(key string) {
						if dumb == "true" {
							key += "\n"
						}
						s.command("write", key)
					}
					key := ">"
					if action == "right" {
						key = "<"
					}
					if action == "skip" {
						key = "/"
					}
					write(key)
					left, right := "left changed", "left changed"
					if action == "right" {
						left, right = "right changed differently", "right changed differently"
					}
					if action == "skip" {
						right = "right changed differently"
					} else {
						s.wait("Proceed with propagating updates")
						if action == "review" {
							write("n")
							s.wait(`\[f\]`)
							write("<")
							s.wait("Proceed with propagating updates")
							left, right = "right changed differently", "right changed differently"
						}
						write("y")
					}
					s.wait("Synchronization complete")
					checkFiles(t, []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: left}, {Side: 2, Path: "f", Kind: "file", Data: right}}, a, b, state)
				})
			}
		}
	}
}

func TestTerminalNavigateAndRevert(t *testing.T) {
	for _, dumb := range []string{"true", "false"} {
		for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
			t.Run(dumb+"/"+engine.name, func(t *testing.T) {
				a, b, state := terminalFixture(t, engine.bin)
				applyOp(t, a, FileOp{Op: "write", Path: "h", Data: "new on left"})
				s := newTerminal(t)
				s.run(engine.bin, state, a, b, "-ui", "text", "-dumbtty="+dumb, "-color=false")
				s.wait(`\[\]`)
				keys := ">pr<y"
				if dumb == "true" {
					keys = ">\np\nr\n<\ny\n"
				}
				s.command("write", keys)
				s.wait("Synchronization complete")
				checkFiles(t, []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "left changed"}, {Side: 2, Path: "f", Kind: "file", Data: "right changed differently"}, {Side: 1, Path: "h", Kind: "absent"}, {Side: 2, Path: "h", Kind: "absent"}}, a, b, state)
			})
		}
	}
}

func TestTerminalProfileKeyAndLabel(t *testing.T) {
	for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
		t.Run(engine.name, func(t *testing.T) {
			a, b, state := terminalFixture(t, engine.bin)
			fixture := &ProfileFixture{Reference: "root = @A\nroot = @B\nkey = 7\nlabel = Parity profile label\n", Port: "roots = new Listing {\n\"@A\"\n\"@B\"\n}\nkey = \"7\"\nlabel = \"Parity profile label\"\n"}
			prepareProfiles(t, fixture, a, b, state)
			must(t, os.Rename(filepath.Join(state, "default.prf"), filepath.Join(state, "chooser.prf")))
			must(t, os.Rename(filepath.Join(state, "default.pkl"), filepath.Join(state, "chooser.pkl")))
			s := newTerminal(t)
			s.run(engine.bin, state, "-i", "-batch", "-ui", "text", "-dumbtty")
			s.wait(`7\s*:\s*chooser\s+Parity profile label`)
			s.command("write", "7\n")
			s.wait("Profile chooser selected")
		})
	}
}

func TestTerminalProfileImmediateKey(t *testing.T) {
	for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
		t.Run(engine.name, func(t *testing.T) {
			a, b, state := terminalFixture(t, engine.bin)
			prepareProfiles(t, &ProfileFixture{Reference: "root = @A\nroot = @B\nkey = 7\nlabel = Immediate profile\n", Port: "roots = new Listing {\n\"@A\"\n\"@B\"\n}\nkey = \"7\"\nlabel = \"Immediate profile\"\n"}, a, b, state)
			for _, ext := range []string{"prf", "pkl"} {
				must(t, os.Rename(filepath.Join(state, "default."+ext), filepath.Join(state, "chooser."+ext)))
			}
			s := newTerminal(t)
			s.run(engine.bin, state, "-i", "-batch", "-ui", "text", "-dumbtty=false", "-color=false")
			s.wait(`7\s*:\s*chooser\s+Immediate profile`)
			s.command("write", "7")
			s.wait("Profile chooser selected")
		})
	}
}

func TestTerminalSortMenu(t *testing.T) {
	for _, dumb := range []string{"true", "false"} {
		for _, tc := range []struct {
			name, commands, skipped string
			flags                   []string
		}{
			{"name", "N", "a", []string{"-sortfirst", "Path z"}},
			{"size", "S", "m-new", nil},
			{"new-first", "W", "m-new", nil},
			{"toggle-new-first", "WW", "a", nil},
			{"restore-default", "SD", "z", []string{"-sortfirst", "Path z"}},
			{"reverse", "R", "z", nil},
		} {
			for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
				t.Run(dumb+"/"+tc.name+"/"+engine.name, func(t *testing.T) {
					base := t.TempDir()
					a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
					for _, dir := range []string{a, b, state} {
						must(t, os.MkdirAll(dir, 0o700))
					}
					applyOps := func(root string) {
						applyOp(t, root, FileOp{Op: "write", Path: "a", Data: "old a"})
						applyOp(t, root, FileOp{Op: "write", Path: "z", Data: "old z"})
					}
					applyOps(a)
					applyOps(b)
					if out, code := runOne(t, engine.bin, a, b, state, nil); code != 0 {
						t.Fatalf("seed exit=%d\n%s", code, out)
					}
					data := map[string]string{"a": strings.Repeat("a", 100), "z": "zz", "m-new": "m"}
					for name, value := range data {
						applyOp(t, a, FileOp{Op: "write", Path: name, Data: value})
					}
					s := newTerminal(t)
					args := []string{a, b, "-ui", "text", "-dumbtty=" + dumb, "-color=false", "-auto"}
					args = append(args, tc.flags...)
					s.run(engine.bin, state, args...)
					s.wait("Proceed with propagating updates")
					keys := tc.commands + "n/g"
					if dumb == "true" {
						keys = strings.Join(strings.Split(keys, ""), "\n") + "\n"
					}
					s.command("write", keys)
					s.wait("Synchronization complete")
					var checks []FileCheck
					for name, value := range data {
						kind := "file"
						if name == tc.skipped {
							switch name {
							case "a":
								value = "old a"
							case "z":
								value = "old z"
							default:
								kind = "absent"
							}
						}
						checks = append(checks, FileCheck{Side: 2, Path: name, Kind: kind, Data: value})
					}
					checkFiles(t, checks, a, b, state)
				})
			}
		}
	}
}

func TestTerminalDirectorySort(t *testing.T) {
	for _, dumb := range []string{"true", "false"} {
		for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
			t.Run(dumb+"/"+engine.name, func(t *testing.T) {
				base := t.TempDir()
				a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
				for _, dir := range []string{a, b, state} {
					must(t, os.MkdirAll(dir, 0o700))
				}
				for _, root := range []string{a, b} {
					for name, size := range map[string]int{"m/a": 10, "m/b": 100, "m/deleted": 99} {
						applyOp(t, root, FileOp{Op: "write", Path: name, Data: strings.Repeat("x", size)})
					}
				}
				if out, code := runOne(t, engine.bin, a, b, state, nil); code != 0 {
					t.Fatalf("seed exit=%d\n%s", code, out)
				}
				for name, size := range map[string]int{"m/a": 20, "m/new": 1, "a-large": 200, "b-mid": 150, "z-small": 100} {
					applyOp(t, a, FileOp{Op: "write", Path: name, Data: strings.Repeat("x", size)})
				}
				applyOp(t, a, FileOp{Op: "rm", Path: "m/deleted"})
				applyOp(t, b, FileOp{Op: "write", Path: "m/other", Data: "o"})
				s := newTerminal(t)
				s.run(engine.bin, state, a, b, "-ui", "text", "-dumbtty="+dumb, "-color=false", "-auto", "-sortbysize", "-atomic", "Path m", "-forcepartial", "Path m -> "+a)
				s.wait("Proceed with propagating updates")
				keys := "Snn/g"
				if dumb == "true" {
					keys = "S\nn\nn\n/\ng\n"
				}
				s.command("write", keys)
				s.wait("Synchronization complete")
				checkFiles(t, []FileCheck{{Side: 2, Path: "m/a", Kind: "file", Data: strings.Repeat("x", 10)}, {Side: 2, Path: "m/deleted", Kind: "file", Data: strings.Repeat("x", 99)}, {Side: 2, Path: "m/other", Kind: "file", Data: "o"}, {Side: 2, Path: "m/new", Kind: "absent"}, {Side: 2, Path: "a-large", Kind: "file", Data: strings.Repeat("x", 200)}, {Side: 2, Path: "b-mid", Kind: "file", Data: strings.Repeat("x", 150)}, {Side: 2, Path: "z-small", Kind: "file", Data: strings.Repeat("x", 100)}}, a, b, state)
			})
		}
	}
}

func TestTerminalMergeConfirmation(t *testing.T) {
	for _, confirm := range []string{"true", "false"} {
		for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
			t.Run("confirm-"+confirm+"/"+engine.name, func(t *testing.T) {
				a, b, state := terminalFixture(t, engine.bin)
				merge := filepath.Join(state, "custom-merge")
				must(t, os.WriteFile(merge, []byte("#!/bin/sh\nset -eu\nprintf merged > \"$1\"\n"), 0o700))
				s := newTerminal(t)
				s.run(engine.bin, state, a, b, "-ui", "text", "-dumbtty", "-auto", "-confirmmerge="+confirm, "-merge", "Name f -> "+merge+" NEW")
				s.wait(`Proceed with propagating updates`)
				s.command("write", "y\n")
				if confirm == "true" {
					s.wait("Commit results of merge")
					checkFiles(t, []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "left changed"}, {Side: 2, Path: "f", Kind: "file", Data: "right changed differently"}}, a, b, state)
					s.command("write", "n\n")
				}
				status := "Synchronization complete"
				if confirm == "true" {
					status = "Synchronization incomplete"
				}
				s.wait(status)
				if confirm == "true" {
					checkFiles(t, []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "left changed"}, {Side: 2, Path: "f", Kind: "file", Data: "right changed differently"}}, a, b, state)
				} else {
					checkFiles(t, []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "merged"}, {Side: 2, Path: "f", Kind: "file", Data: "merged"}}, a, b, state)
					var screen struct {
						Text string `json:"text"`
					}
					must(t, json.Unmarshal(s.command("text", "--full"), &screen))
					if strings.Contains(screen.Text, "Commit results of merge") {
						t.Error("confirmmerge=false still prompted for merge confirmation")
					}
				}
			})
		}
	}
}

func TestTerminalMergeAccept(t *testing.T) {
	for _, answer := range []string{"y", "g"} {
		for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
			t.Run(answer+"/"+engine.name, func(t *testing.T) {
				a, b, state := terminalFixture(t, engine.bin)
				s := newTerminal(t)
				s.run(engine.bin, state, a, b, "-ui", "text", "-dumbtty", "-auto", "-confirmmerge", "-merge", "Name f -> printf merged > NEW")
				s.wait("Proceed with propagating updates")
				s.command("write", "y\n")
				s.wait("Commit results of merge")
				s.command("write", answer+"\n")
				s.wait("Synchronization complete")
				checkFiles(t, []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "merged"}, {Side: 2, Path: "f", Kind: "file", Data: "merged"}}, a, b, state)
			})
		}
	}
}
