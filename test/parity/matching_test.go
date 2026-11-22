package parity

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type matchingCase struct {
	name, keys   string
	overrides    map[string]string
	skipped      int
	discarded    []string
	diff         bool
	filteredList bool
}

var matchingCases = []matchingCase{
	{name: "all-left", keys: "A>g", overrides: map[string]string{"01-conflict": "L", "02-merge": "L", "03-mixed": "L", "20-right": "L"}},
	{name: "left-selector", keys: "1<g", overrides: map[string]string{"10-left": "R", "30-props": "R"}},
	{name: "right-selector", keys: "2>g", overrides: map[string]string{"20-right": "L"}},
	{name: "conflicts", keys: "C>g", overrides: map[string]string{"01-conflict": "L", "03-mixed": "L"}},
	{name: "merge-skip", keys: "M/g", overrides: map[string]string{"02-merge": "S"}},
	{name: "merge-action", keys: "Mmg"},
	{name: "properties", keys: "P<g", overrides: map[string]string{"30-props": "R"}},
	{name: "properties-alias", keys: "=<g", overrides: map[string]string{"30-props": "R"}},
	{name: "intersection", keys: "1P&<g", overrides: map[string]string{"30-props": "R"}},
	{name: "union", keys: "12|/g", overrides: map[string]string{"10-left": "S", "20-right": "S", "30-props": "S"}},
	{name: "invert-selector", keys: "C!/g", overrides: map[string]string{"02-merge": "S", "10-left": "S", "20-right": "S", "30-props": "S"}},
	{name: "match-none", keys: "AX>g"},
	{name: "pop", keys: "C1D>g", overrides: map[string]string{"01-conflict": "L", "03-mixed": "L"}},
	{name: "pop-alias", keys: "C1_>g", overrides: map[string]string{"01-conflict": "L", "03-mixed": "L"}},
	{name: "clear", keys: "CU>g", overrides: map[string]string{"00-current": "L"}},
	{name: "disabled-operations", keys: "X&|DU>g", overrides: map[string]string{"00-current": "L"}},
	{name: "missing-operand", keys: "C&>g", overrides: map[string]string{"01-conflict": "L", "03-mixed": "L"}},
	{name: "dynamic", keys: "C>/g", overrides: map[string]string{"01-conflict": "L", "03-mixed": "L"}},
	{name: "revert", keys: "C>Arg"},
	{name: "invert-actions", keys: "Aig", overrides: map[string]string{"10-left": "R", "20-right": "L", "30-props": "R"}},
	{name: "discard-matches", keys: "C-g", skipped: 1, discarded: []string{"01-conflict", "03-mixed"}},
	{name: "discard-all", keys: "A-g", skipped: 1, overrides: map[string]string{"02-merge": "S", "10-left": "S", "20-right": "S", "30-props": "S"}, discarded: []string{"01-conflict", "03-mixed"}},
	{name: "discard-current", keys: "-g", skipped: 2, discarded: []string{"00-current"}},
	{name: "filtered-list", keys: "CLdg", diff: true, filteredList: true},
	{name: "filtered-details", keys: "Cldg", diff: true, filteredList: true},
	{name: "diff", keys: "Cdg", diff: true},
	{name: "details", keys: "Cxg"},
	{name: "newer", keys: "C]g", overrides: map[string]string{"01-conflict": "L", "03-mixed": "R"}},
	{name: "older", keys: "C[g", overrides: map[string]string{"01-conflict": "R", "03-mixed": "L"}},
	{name: "changed-content", keys: "Ccg", overrides: map[string]string{"03-mixed": "L"}},
	{name: "review-resets", keys: "Csn>g", overrides: map[string]string{"00-current": "L"}},
	{name: "back-resets", keys: "Csp<g", overrides: map[string]string{"30-props": "R"}},
}

func matchingFixture(t *testing.T, bin, engine string, remote bool) (a, b, state, uri string, left, right map[string]string) {
	t.Helper()
	base := t.TempDir()
	a, b, state = filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
	for _, dir := range []string{a, b, state} {
		must(t, os.MkdirAll(dir, 0o700))
	}
	left = map[string]string{"00-current": "cur-left", "01-conflict": "con-left", "02-merge": "merge-left", "03-mixed": "content-change", "10-left": "left-change", "20-right": "original", "30-props": "original"}
	right = map[string]string{"00-current": "cur-right", "01-conflict": "con-right", "02-merge": "merge-right", "03-mixed": "original", "10-left": "original", "20-right": "right-change", "30-props": "original"}
	for _, root := range []string{a, b} {
		for name := range left {
			applyOp(t, root, FileOp{Op: "write", Path: name, Data: "original"})
		}
	}
	var output string
	var code int
	if remote {
		if !sshAvail() {
			t.Skip("loopback SSH unavailable")
		}
		uri = "ssh://localhost" + b
		if engine == "reference" {
			uri = "ssh://localhost//" + b
		}
		output, code = runOneSSH(t, bin, a, uri, state, bin, nil)
	} else {
		output, code = runOne(t, bin, a, b, state, nil)
	}
	if code != 0 {
		t.Fatalf("seed exit=%d\n%s", code, output)
	}
	for name, data := range left {
		applyOp(t, a, FileOp{Op: "write", Path: name, Data: data})
	}
	for name, data := range right {
		applyOp(t, b, FileOp{Op: "write", Path: name, Data: data})
	}
	applyOp(t, a, FileOp{Op: "chmod", Path: "30-props", Mode: 0o640})
	applyOp(t, b, FileOp{Op: "chmod", Path: "03-mixed", Mode: 0o600})
	for name, times := range map[string][2]int64{"01-conflict": {2000, 1000}, "03-mixed": {1000, 2000}} {
		applyOp(t, a, FileOp{Op: "touch", Path: name, Mtime: times[0]})
		applyOp(t, b, FileOp{Op: "touch", Path: name, Mtime: times[1]})
	}
	return a, b, state, uri, left, right
}

func checkMatchingResult(t *testing.T, tc matchingCase, a, b, state string, left, right map[string]string) {
	t.Helper()
	directions := map[string]string{"00-current": "S", "01-conflict": "S", "02-merge": "M", "03-mixed": "S", "10-left": "L", "20-right": "R", "30-props": "L"}
	for name, direction := range tc.overrides {
		directions[name] = direction
	}
	var checks []FileCheck
	for name, direction := range directions {
		l, r := left[name], right[name]
		lm, rm := os.FileMode(0o644), os.FileMode(0o644)
		if name == "30-props" {
			lm = 0o640
		}
		if name == "03-mixed" {
			rm = 0o600
		}
		switch direction {
		case "L":
			r, rm = l, lm
		case "R":
			l, lm = r, rm
		case "M":
			l, r = "merged", "merged"
		}
		checks = append(checks, FileCheck{Side: 1, Path: name, Kind: "file", Data: l}, FileCheck{Side: 2, Path: name, Kind: "file", Data: r})
		for root, mode := range map[string]os.FileMode{a: lm, b: rm} {
			info, err := os.Stat(filepath.Join(root, name))
			must(t, err)
			if info.Mode().Perm() != mode {
				t.Errorf("%s/%s mode=%o want %o", root, name, info.Mode().Perm(), mode)
			}
		}
	}
	checkFiles(t, checks, a, b, state)
}

func TestMatchingCommands(t *testing.T) {
	for _, remote := range []bool{false, true} {
		transport := "local"
		if remote {
			transport = "ssh"
		}
		for _, tc := range matchingCases {
			for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
				t.Run(transport+"/"+tc.name+"/"+engine.name, func(t *testing.T) {
					a, b, state, uri, left, right := matchingFixture(t, engine.bin, engine.name, remote)
					diff := filepath.Join(state, "bulk-diff")
					must(t, os.WriteFile(diff, []byte("#!/bin/sh\nbasename \"$1\" >> \"$0.log\"\nprintf 'BULK_DIFF_DONE\\n'\n"), 0o700))
					flags := []string{"-batch=false", "-color=false", "-confirmmerge=false", "-merge", "Name 02-merge -> printf merged > NEW", "-diff", "'" + strings.ReplaceAll(diff, "'", "'\\''") + "' CURRENT1 CURRENT2"}
					input := strings.Join(strings.Split(tc.keys, ""), "\n") + "\n"
					var output string
					var code int
					if remote {
						output, code = runOneSSH(t, engine.bin, a, uri, state, engine.bin, flags, input)
					} else {
						output, code = runOne(t, engine.bin, a, b, state, flags, input)
					}
					if code != 1 {
						t.Fatalf("exit=%d want 1\n%s", code, output)
					}
					checkMatchingResult(t, tc, a, b, state, left, right)
					if tc.skipped > 0 && !strings.Contains(output, strconv.Itoa(tc.skipped)+" skipped") {
						t.Errorf("discarded items still counted as skipped\n%s", output)
					}
					if tc.diff {
						data, err := os.ReadFile(diff + ".log")
						must(t, err)
						if got := strings.Fields(string(data)); !slices.Equal(got, []string{"01-conflict", "03-mixed"}) {
							t.Errorf("diff targets=%v", got)
						}
					}
					if tc.filteredList {
						before := strings.SplitN(output, "[] d", 2)[0]
						for _, name := range []string{"02-merge", "10-left", "20-right", "30-props"} {
							if strings.Contains(before, name) {
								t.Errorf("nonmatching item %s in filtered listing\n%s", name, before)
							}
						}
					}
					if len(tc.discarded) > 0 {
						flags = []string{"-color=false", "-confirmmerge=false", "-merge", "Name 02-merge -> printf merged > NEW"}
						if remote {
							output, code = runOneSSH(t, engine.bin, a, uri, state, engine.bin, flags)
						} else {
							output, code = runOne(t, engine.bin, a, b, state, flags)
						}
						if code != 1 {
							t.Errorf("retry exit=%d\n%s", code, output)
						}
						for _, name := range tc.discarded {
							if !slices.Contains(decisions(output), "<-?-> "+name) {
								t.Errorf("discarded path %s incorrectly advanced its archive\n%s", name, output)
							}
						}
					}
				})
			}
		}
	}
}

func TestTerminalMatching(t *testing.T) {
	for _, dumb := range []string{"true", "false"} {
		for _, tc := range matchingCases {
			if !slices.Contains([]string{"dynamic", "intersection", "discard-all", "review-resets"}, tc.name) {
				continue
			}
			for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
				t.Run(dumb+"/"+tc.name+"/"+engine.name, func(t *testing.T) {
					a, b, state, _, left, right := matchingFixture(t, engine.bin, engine.name, false)
					s := newTerminal(t)
					s.run(engine.bin, state, a, b, "-ui", "text", "-dumbtty="+dumb, "-color=false", "-confirmmerge=false", "-merge", "Name 02-merge -> printf merged > NEW")
					s.wait("\\[\\]")
					keys := tc.keys
					if dumb == "true" {
						keys = strings.Join(strings.Split(keys, ""), "\n") + "\n"
					}
					s.command("write", keys)
					s.wait("Synchronization complete")
					checkMatchingResult(t, tc, a, b, state, left, right)
				})
			}
		}
	}
}
