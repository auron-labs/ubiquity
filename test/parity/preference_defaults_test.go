package parity

import "testing"

func TestTimeDirectionPreferences(t *testing.T) {
	for _, remote := range []bool{false, true} {
		transport := "local"
		if remote {
			transport = "ssh"
		}
		for _, pref := range []string{"force", "prefer", "forcepartial", "preferpartial"} {
			for _, value := range []string{"older", "newer"} {
				t.Run(transport+"/"+pref+"/"+value, func(t *testing.T) {
					argument := value
					if pref == "forcepartial" || pref == "preferpartial" {
						argument = "Name f -> " + value
					}
					code := 0
					left := "newer"
					if value == "older" {
						code, left = 3, "older"
					}
					s := Scenario{Name: pref + "-" + value, Steps: []Step{{Name: "validate time preference without times", Flags: []string{"-times=false", "-" + pref, argument}, Ops: []FileOp{
						{Op: "write", Path: "f", Data: "older", Side: 1, Mtime: 1000},
						{Op: "write", Path: "f", Data: "newer", Side: 2, Mtime: 2000},
					}, Expect: Expect{Code: code}, Checks: []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: left}, {Side: 2, Path: "f", Kind: "file", Data: "newer"}}}}}
					if remote {
						RunSSH(t, s)
					} else {
						Run(t, s)
					}
				})
			}
		}
	}
}

func TestFATProfileDefaults(t *testing.T) {
	for _, remote := range []bool{false, true} {
		transport := "local"
		if remote {
			transport = "ssh"
		}
		for _, tc := range []struct {
			name, reference, port string
			flags                 []string
			links                 bool
		}{
			{"profile-fat", "fat = true\n", "fat = true\n", nil, false},
			{"cli-enables-fat", "", "", []string{"-fat"}, false},
			{"cli-disables-fat", "fat = true\n", "fat = true\n", []string{"-fat=false"}, true},
			{"profile-explicit-default-values", "fat = true\nperms = 511\ndontchmod = false\nlinks = true\nignorecase = false\nignoreinodenumbers = false\n", "fat = true\nperms = 511\ndontchmod = false\nlinks = \"true\"\nignorecase = \"false\"\nignoreinodenumbers = false\n", nil, true},
		} {
			t.Run(transport+"/"+tc.name, func(t *testing.T) {
				kind := "absent"
				if tc.links {
					kind = "symlink"
				}
				s := Scenario{Name: tc.name, Profiles: &ProfileFixture{Reference: tc.reference, Port: tc.port}, Steps: []Step{{Name: "apply native profile and CLI defaults", Flags: tc.flags, Ops: []FileOp{
					{Op: "write", Path: "f", Data: "payload", Side: 1},
					{Op: "chmod", Path: "f", Mode: 0o600, Side: 1},
					{Op: "symlink", Path: "link", Data: "f", Side: 1},
				}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "payload"}, {Side: 2, Path: "link", Kind: kind, Data: "f"}}}}}
				if remote {
					RunSSH(t, s)
				} else {
					Run(t, s)
				}
			})
		}
	}
}

func TestSizeThresholdNodeTypes(t *testing.T) {
	for _, remote := range []bool{false, true} {
		name := "local"
		if remote {
			name = "ssh"
		}
		t.Run(name, func(t *testing.T) {
			s := Scenario{Name: "size-threshold-node-types", Steps: []Step{{Name: "limit files and directories while allowing links", Flags: []string{"-maxsizethreshold", "0"}, Ops: []FileOp{
				{Op: "write", Path: "flat", Data: "blocked file", Side: 1},
				{Op: "write", Path: "d/inside", Data: "directory payload", Side: 1},
				{Op: "symlink", Path: "link", Data: "d/inside", Side: 1},
			}, Expect: Expect{Code: 1}, Checks: []FileCheck{{Side: 2, Path: "flat", Kind: "absent"}, {Side: 2, Path: "d", Kind: "absent"}, {Side: 2, Path: "link", Kind: "symlink", Data: "d/inside"}}}}}
			if remote {
				RunSSH(t, s)
			} else {
				Run(t, s)
			}
		})
	}
}
