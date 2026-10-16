package cli

import "testing"

// Values that look like flags must survive preprocess verbatim:
// "-sshargs -C", "-sshargs -o BatchMode=yes", negative numbers, and
// "spec -> value" list entries all keep their bytes (C-CLI-2: non-bool
// prefs take `-name v`).
func TestFlagValuesWithDashes(t *testing.T) {
	p, err := Parse([]string{"/a", "/b", "-sshargs", "-o BatchMode=yes -o ConnectTimeout=5"})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Overrides["sshargs"]; len(got) != 1 || got[0] != "-o BatchMode=yes -o ConnectTimeout=5" {
		t.Fatalf("sshargs=%v", got)
	}
	p, err = Parse([]string{"/a", "/b", "-sshargs=-C"})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Overrides["sshargs"]; len(got) != 1 || got[0] != "-C" {
		t.Fatalf("sshargs=%v", got)
	}
	// int pref with a negative value
	p, err = Parse([]string{"/a", "/b", "-maxsizethreshold", "-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Overrides["maxsizethreshold"]; len(got) != 1 || got[0] != "-1" {
		t.Fatalf("maxsizethreshold=%v", got)
	}
	// a bool flag does NOT consume the next arg even if it looks like a flag
	p, err = Parse([]string{"/a", "/b", "-batch", "-times"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Overrides["batch"]) != 1 || len(p.Overrides["times"]) != 1 {
		t.Fatalf("overrides=%v", p.Overrides)
	}
}
