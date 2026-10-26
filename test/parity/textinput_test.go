package parity

import "testing"

func TestTextInputInitialization(t *testing.T) {
	for _, transport := range []string{"local", "ssh"} {
		for _, populated := range []bool{false, true} {
			name := "empty"
			if populated {
				name = "identical-files"
			}
			t.Run(transport+"/"+name, func(t *testing.T) {
				s := Scenario{Name: name}
				if populated {
					s.Init = []FileOp{{Op: "write", Path: "f", Data: "same"}}
				}
				interactive := []string{"-batch=false", "-dumbtty=true"}
				warning := []OutputCheck{{Pattern: "No archive files were found"}}
				s.Steps = []Step{
					{Name: "EOF before initial scan", Flags: interactive, Expect: Expect{Code: 3}, OutputChecks: warning},
					{Name: "EOF does not initialize archive", Flags: interactive, Expect: Expect{Code: 3}, OutputChecks: warning},
					{Name: "reject initial warning", Flags: interactive, Input: "n\n", Expect: Expect{Code: 3}, OutputChecks: warning},
					{Name: "accept initial warning", Flags: interactive, Input: "\n", Expect: Expect{Code: 0}, OutputChecks: warning},
					{Name: "initialized archive needs no input", Flags: interactive, Expect: Expect{Code: 0}, OutputChecks: []OutputCheck{{Pattern: "No archive files were found", Absent: true}}},
				}
				if transport == "ssh" {
					RunSSH(t, s)
				} else {
					Run(t, s)
				}
			})
		}
		t.Run(transport+"/ignorearchives", func(t *testing.T) {
			s := Scenario{Name: "ignore archives", Steps: []Step{{Name: "no startup confirmation", Flags: []string{"-batch=false", "-ignorearchives"}, Expect: Expect{Code: 0}, OutputChecks: []OutputCheck{{Pattern: "No archive files were found", Absent: true}}}}}
			if transport == "ssh" {
				RunSSH(t, s)
			} else {
				Run(t, s)
			}
		})
	}
}

func TestTextInputBufferedMerge(t *testing.T) {
	for _, transport := range []string{"local", "ssh"} {
		for _, tc := range []struct {
			name, input string
			code        int
			accept      bool
		}{
			{"separate-lines", "y\ny\n", 0, true},
			{"one-line", "yy\n", 0, true},
			{"reject", "y\nn\n", 2, false},
			{"EOF-at-commit", "y\n", 3, false},
		} {
			t.Run(transport+"/"+tc.name, func(t *testing.T) {
				left, right := "left", "right changed"
				if tc.accept {
					left, right = "merged", "merged"
				}
				s := Scenario{Name: tc.name, Init: []FileOp{{Op: "write", Path: "f", Data: "original"}}, Steps: []Step{
					{Name: "establish", Expect: Expect{Code: 0}},
					{Name: "merge confirmations", Flags: []string{"-batch=false", "-auto", "-confirmmerge", "-merge", "Name f -> printf merged > NEW"}, Input: tc.input,
						Ops:    []FileOp{{Op: "write", Side: 1, Path: "f", Data: "left"}, {Op: "write", Side: 2, Path: "f", Data: "right changed"}},
						Expect: Expect{Code: tc.code}, Checks: []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: left}, {Side: 2, Path: "f", Kind: "file", Data: right}}},
				}}
				if tc.code == 3 {
					s.Steps = append(s.Steps, Step{Name: "retry sees unchanged history and retained diagnostics", Expect: Expect{Code: 1}, Checks: []FileCheck{
						{Side: 1, Path: "f", Kind: "file", Data: "left"}, {Side: 2, Path: "f", Kind: "file", Data: "right changed"},
						{Side: 2, Path: ".unison.merge1-f", Kind: "file", Data: "left"},
						{Side: 2, Path: ".unison.merge2-f", Kind: "file", Data: "right changed"},
						{Side: 2, Path: ".unison.mergenew1-f", Kind: "file", Data: "merged"},
					}})
				}
				if transport == "ssh" {
					RunSSH(t, s)
				} else {
					Run(t, s)
				}
			})
		}
	}
}
