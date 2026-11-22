package parity

import (
	"strings"
	"testing"
)

func TestSortPreferences(t *testing.T) {
	for _, remote := range []bool{false, true} {
		transport := "local"
		if remote {
			transport = "ssh"
		}
		for _, tc := range []struct {
			name  string
			flags []string
		}{
			{"default", nil},
			{"size", []string{"-sortbysize"}},
			{"new-first", []string{"-sortnewfirst", "-sortbysize"}},
			{"first-last", []string{"-sortfirst", "Path z-old", "-sortlast", "Path c-reverse", "-sortlast", "Path p-conflict", "-sortbysize"}},
			{"overlapping-patterns", []string{"-sortfirst", "Path c-reverse", "-sortlast", "Path c-reverse", "-sortbysize"}},
		} {
			t.Run(transport+"/"+tc.name, func(t *testing.T) {
				s := Scenario{Name: tc.name, Init: []FileOp{
					{Op: "write", Path: "a-props", Data: strings.Repeat("a", 80)},
					{Op: "write", Path: "b-delete", Data: strings.Repeat("b", 40)},
					{Op: "write", Path: "c-reverse", Data: strings.Repeat("c", 100)},
					{Op: "write", Path: "p-conflict", Data: "original"},
					{Op: "write", Path: "z-old", Data: "original"},
				}, Steps: []Step{
					{Name: "establish", Expect: Expect{Code: 0}},
					{Name: "ordered changes", Flags: tc.flags, Expect: Expect{Code: 1}, CompareOrder: true, Ops: []FileOp{
						{Op: "chmod", Side: 1, Path: "a-props", Mode: 0o640},
						{Op: "rm", Side: 1, Path: "b-delete"},
						{Op: "write", Side: 2, Path: "c-reverse", Data: "new"},
						{Op: "write", Side: 1, Path: "p-conflict", Data: "left"},
						{Op: "write", Side: 2, Path: "p-conflict", Data: "right"},
						{Op: "write", Side: 1, Path: "d-dir/a", Data: strings.Repeat("d", 100)},
						{Op: "write", Side: 1, Path: "d-dir/b", Data: strings.Repeat("e", 100)},
						{Op: "symlink", Side: 1, Path: "e-link", Data: "missing target"},
						{Op: "write", Side: 1, Path: "z-new", Data: "zz"},
						{Op: "write", Side: 1, Path: "z-old", Data: "12345678"},
					}},
				}}
				if remote {
					RunSSH(t, s)
				} else {
					Run(t, s)
				}
			})
		}
		t.Run(transport+"/archived-directory-size", func(t *testing.T) {
			s := Scenario{Name: "directory size", Init: []FileOp{{Op: "write", Path: "m/a", Data: strings.Repeat("a", 10)}, {Op: "write", Path: "m/b", Data: strings.Repeat("b", 100)}, {Op: "write", Path: "m/deleted", Data: strings.Repeat("c", 99)}}, Steps: []Step{
				{Name: "establish", Expect: Expect{Code: 0}},
				{Name: "directory includes retained children", Flags: []string{"-sortbysize", "-atomic", "Path m", "-forcepartial", "Path m -> @A"}, CompareOrder: true, Expect: Expect{Code: 0}, Ops: []FileOp{
					{Op: "write", Side: 1, Path: "m/a", Data: strings.Repeat("a", 20)},
					{Op: "rm", Side: 1, Path: "m/deleted"},
					{Op: "write", Side: 1, Path: "m/new", Data: "n"},
					{Op: "write", Side: 2, Path: "m/other", Data: "o"},
					{Op: "write", Side: 1, Path: "a-large", Data: strings.Repeat("l", 200)},
					{Op: "write", Side: 1, Path: "z-small", Data: strings.Repeat("s", 100)},
				}},
			}}
			if remote {
				RunSSH(t, s)
			} else {
				Run(t, s)
			}
		})
	}
}

func TestSortPatternValidation(t *testing.T) {
	for _, remote := range []bool{false, true} {
		transport := "local"
		if remote {
			transport = "ssh"
		}
		for _, flag := range []string{"-sortfirst", "-sortlast"} {
			t.Run(transport+"/"+flag, func(t *testing.T) {
				s := Scenario{Name: "invalid sort pattern", Steps: []Step{{Name: "reject before synchronization", Flags: []string{flag, "Regex ["}, Expect: Expect{Code: 3, Items: decisionCount(0)}}}}
				if remote {
					RunSSH(t, s)
				} else {
					Run(t, s)
				}
			})
		}
	}
}
