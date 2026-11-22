package scan

import "testing"

func TestTreeRejectsEscapingSubpaths(t *testing.T) {
	for _, p := range []string{"../outside", "d/../outside", "/outside"} {
		if _, _, err := Tree(t.TempDir(), []string{p}, &Options{}); err == nil {
			t.Errorf("accepted unsafe scan path %q", p)
		}
	}
}

func TestMissingRootStillFails(t *testing.T) {
	if _, _, err := Tree(t.TempDir()+"/missing", nil, &Options{}); err == nil {
		t.Fatal("missing root was silently treated as empty")
	}
}
