package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRawSymlinkRootSelectorsRemainEffective(t *testing.T) {
	for _, pref := range []string{"noupdate", "noupdatepartial"} {
		t.Run(pref, func(t *testing.T) {
			a, b, st := setup(t)
			aliasA, aliasB := a+"-alias", b+"-alias"
			if err := os.Symlink(a, aliasA); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(b, aliasB); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(a, "f"), "base")
			if code, out := runSync(t, aliasA, aliasB, st, nil); code != 0 {
				t.Fatalf("seed %d: %s", code, out)
			}
			writeFile(t, filepath.Join(b, "f"), "wrong direction")
			if code, out := runSync(t, aliasA, aliasB, st, map[string]string{"force": aliasA}); code != 0 {
				t.Fatalf("valid raw force root rejected %d: %s", code, out)
			}
			if readFile(t, filepath.Join(b, "f")) != "base" {
				t.Fatal("raw force did not select A")
			}
			writeFile(t, filepath.Join(a, "f"), "blocked update")
			value := aliasB
			if pref == "noupdatepartial" {
				value = "Name f -> " + aliasB
			}
			if code, out := runSync(t, aliasA, aliasB, st, map[string]string{pref: value}); code != 1 {
				t.Fatalf("raw cancellation root ignored %d: %s", code, out)
			}
			if readFile(t, filepath.Join(b, "f")) != "base" {
				t.Fatal("cancellation failed")
			}
		})
	}
}
