package parity

import (
	"slices"
	"testing"
)

func patternLanguageScenarios() []Scenario {
	var scenarios []Scenario
	for _, tc := range []struct {
		name, spec     string
		files, ignored []string
		code           int
	}{
		{"bare-arrow", "Path a->b", []string{"a->b", "a"}, []string{"a->b"}, 0},
		{"body-nonbreaking-space", "Path \u00a0f", []string{"\u00a0f", "f"}, []string{"\u00a0f"}, 0},
		{"leading-space", " Path f", []string{"f"}, nil, 3},
		{"newline-dot", "Regex a.b", []string{"a\nb", "acb", "ab"}, []string{"a\nb", "acb"}, 0},
		{"begin-line-anchor", "Regex .*^b.*", []string{"a\nb\nc", "abc"}, []string{"a\nb\nc", "abc"}, 0},
		{"mid-line-anchor", "Regex a^bc", []string{"abc"}, nil, 0},
		{"end-line-anchor", "Regex .*b$.*", []string{"a\nb\nc", "abc"}, []string{"a\nb\nc"}, 0},
		{"leading-literal-alternation", "Regex |f", []string{"|f", "f"}, []string{"|f"}, 0},
		{"literal-class-backslash", `Regex [\n]`, []string{"n", "\\", "\n", "f"}, []string{"n", "\\"}, 0},
		{"collating-element", "Regex [[.f.]]", []string{"f", "g"}, []string{"f"}, 0},
		{"reversed-range", "Regex [z-a]", []string{"a", "f", "z", "#"}, []string{"a", "f", "z"}, 0},
		{"bounded-repeat", "Regex f{2}", []string{"f", "ff", "fff"}, []string{"ff"}, 0},
		{"large-repeat", "Regex f{1001}", []string{"f"}, nil, 0},
		{"symbolic-repeat", "Regex f{1000000000}", []string{"f"}, nil, 0},
		{"tagged-repeat-wrap", "Regex f{11000000000000000000}", []string{"f"}, nil, 0},
		{"nested-repeat", "Regex (f{20}){51}", []string{"f"}, nil, 0},
		{"digit-escape-rejected", `Regex \d+`, []string{"f"}, nil, 3},
		{"word-boundary-rejected", `Regex \bf\b`, []string{"f"}, nil, 3},
		{"noncapturing-group-rejected", "Regex (?:f)", []string{"f"}, nil, 3},
		{"inline-flags-rejected", "Regex (?i)f", []string{"f"}, nil, 3},
		{"empty-group-rejected", "Regex ()", []string{"f"}, nil, 3},
		{"empty-alternative-rejected", "Regex f|", []string{"f"}, nil, 3},
		{"posix-class-rejected", "Regex [[:alpha:]]", []string{"f"}, nil, 3},
		{"repeated-quantifier-rejected", "Regex f??", []string{"f"}, nil, 3},
		{"nonnumeric-repeat-rejected", "Regex f{x}", []string{"f"}, nil, 3},
		{"missing-minimum-rejected", "Regex f{,2}", []string{"f"}, nil, 3},
		{"trailing-backslash-rejected", "Regex \\", []string{"f"}, nil, 3},
	} {
		step := Step{Name: "apply source pattern grammar", Flags: []string{"-ignore", tc.spec}, Expect: Expect{Code: tc.code}}
		for _, file := range tc.files {
			step.Ops = append(step.Ops, FileOp{Op: "write", Side: 1, Path: file, Data: "payload"})
			kind := "file"
			if tc.code != 0 || slices.Contains(tc.ignored, file) {
				kind = "absent"
			}
			step.Checks = append(step.Checks, FileCheck{Side: 1, Path: file, Kind: "file", Data: "payload"}, FileCheck{Side: 2, Path: file, Kind: kind, Data: "payload"})
		}
		scenarios = append(scenarios, Scenario{Name: tc.name, Steps: []Step{step}})
	}
	for _, tc := range []struct{ name, path, spec string }{
		{"last-value-separator", "a -> b", "Path a -> b -> @A"},
		{"below-path-newline", "dir/a\nb", "BelowPath dir -> @A"},
	} {
		scenarios = append(scenarios, Scenario{Name: tc.name, Steps: []Step{{
			Name: "resolve using associated pattern", Flags: []string{"-forcepartial", tc.spec},
			Ops:    []FileOp{{Op: "write", Side: 1, Path: tc.path, Data: "selected"}, {Op: "write", Side: 2, Path: tc.path, Data: "other"}},
			Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 1, Path: tc.path, Kind: "file", Data: "selected"}, {Side: 2, Path: tc.path, Kind: "file", Data: "selected"}},
		}}})
	}
	scenarios = append(scenarios, Scenario{Name: "partial-without-associated-value", Steps: []Step{{
		Name: "matched plain direction pattern fails before propagation", Flags: []string{"-forcepartial", "Path f"},
		Ops:    []FileOp{{Op: "write", Side: 1, Path: "f", Data: "first"}, {Op: "write", Side: 2, Path: "f", Data: "second"}},
		Expect: Expect{Code: 3}, Checks: []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "first"}, {Side: 2, Path: "f", Kind: "file", Data: "second"}},
	}}})
	scenarios = append(scenarios, Scenario{Name: "repeated-conditional-anchor", Steps: []Step{{
		Name: "preserve source anchor/repetition semantics", Flags: []string{"-forcepartial", "Regex (^|a){2} -> @A"},
		Ops:    []FileOp{{Op: "write", Side: 1, Path: "a", Data: "first"}, {Op: "write", Side: 2, Path: "a", Data: "second"}},
		Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 1, Path: "a", Kind: "file", Data: "first"}, {Side: 2, Path: "a", Kind: "file", Data: "first"}},
	}}})
	scenarios = append(scenarios, Scenario{Name: "latin-byte-regex", Steps: []Step{{
		Name: "fold Latin-1 bytes in regex classes", Flags: []string{"-ignorecase=true", "-unicode=false", "-ignore", "Regex [\xe0]{1001}|[\xe0]"},
		Ops:    []FileOp{{Op: "write", Side: 1, Path: "\xc0", Data: "ignored"}, {Op: "write", Side: 1, Path: "f", Data: "kept"}},
		Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "\xc0", Kind: "absent"}, {Side: 2, Path: "f", Kind: "file", Data: "kept"}},
	}}})
	scenarios = append(scenarios, Scenario{Name: "combined-anchor-cache", Steps: []Step{{
		Name: "initialize combined predicate before matching", Flags: []string{"-ignore", "Regex a^bc", "-ignore", "Regex ^z"},
		Ops:    []FileOp{{Op: "write", Side: 1, Path: "abc", Data: "ignored"}, {Op: "write", Side: 1, Path: "z", Data: "ignored"}, {Op: "write", Side: 1, Path: "f", Data: "kept"}},
		Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "abc", Kind: "absent"}, {Side: 2, Path: "z", Kind: "absent"}, {Side: 2, Path: "f", Kind: "file", Data: "kept"}},
	}}})
	for _, tc := range []struct {
		name  string
		flags []string
		code  int
		copy  bool
	}{
		{"unmatched-plain-partial", []string{"-forcepartial", "Path other"}, 1, false},
		{"forced-partial-priority", []string{"-forcepartial", "Path f -> @A", "-preferpartial", "Path f -> @B"}, 0, true},
		{"forced-global-priority", []string{"-force", "@A", "-prefer", "@B"}, 0, true},
		{"forced-partial-skips-plain-prefer", []string{"-forcepartial", "Path f -> @A", "-preferpartial", "Path f"}, 0, true},
	} {
		second := "second"
		if tc.copy {
			second = "first"
		}
		scenarios = append(scenarios, Scenario{Name: tc.name, Steps: []Step{{
			Name: "apply mapped preference priority", Flags: tc.flags,
			Ops:    []FileOp{{Op: "write", Side: 1, Path: "f", Data: "first"}, {Op: "write", Side: 2, Path: "f", Data: "second"}},
			Expect: Expect{Code: tc.code}, Checks: []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "first"}, {Side: 2, Path: "f", Kind: "file", Data: second}},
		}}})
	}
	for _, tc := range []struct {
		name, flagsValue string
		both             bool
		code             int
	}{
		{"all-cancellation-mappings", "Path f -> @A", true, 1},
		{"plain-cancellation-inactive", "Path f", false, 0},
	} {
		flags := []string{"-nocreationpartial", tc.flagsValue}
		kind := "file"
		if tc.both {
			flags = append(flags, "-nocreationpartial", "Path f -> @B")
			kind = "absent"
		}
		scenarios = append(scenarios, Scenario{Name: tc.name, Steps: []Step{{
			Name: "combine associated cancellation roots", Flags: flags,
			Ops: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "payload"}}, Expect: Expect{Code: tc.code},
			Checks: []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "payload"}, {Side: 2, Path: "f", Kind: kind, Data: "payload"}},
		}}})
	}
	return scenarios
}

func TestPatternLanguage(t *testing.T) {
	for _, s := range patternLanguageScenarios() {
		t.Run(s.Name, func(t *testing.T) { localLane.run(t, s) })
	}
}

func TestSSHPatternLanguage(t *testing.T) {
	for _, s := range patternLanguageScenarios() {
		t.Run(s.Name, func(t *testing.T) { sshLane.run(t, s) })
	}
}
