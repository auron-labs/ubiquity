package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAbsentRequestedPathsCanBeCreatedAndDeleted(t *testing.T) {
	for _, name := range []string{"d", "f"} {
		t.Run(name, func(t *testing.T) {
			a, b, st := setup(t)
			file := name
			if name == "d" {
				file = "d/child"
			}
			writeFile(t, filepath.Join(a, file), "new data")
			writeFile(t, filepath.Join(b, "outside"), "untouched")
			ov := map[string]string{"path": name, "confirmbigdel": "false"}
			if code, out := runSync(t, a, b, st, ov); code != 0 {
				t.Fatalf("create %d: %s", code, out)
			}
			if got := readFile(t, filepath.Join(b, file)); got != "new data" {
				t.Fatal(got)
			}
			os.RemoveAll(filepath.Join(a, name))
			if code, out := runSync(t, a, b, st, ov); code != 0 {
				t.Fatalf("delete %d: %s", code, out)
			}
			if _, err := os.Stat(filepath.Join(b, name)); !os.IsNotExist(err) {
				t.Fatal("requested path not deleted")
			}
			if readFile(t, filepath.Join(b, "outside")) != "untouched" {
				t.Fatal("scope escaped")
			}
		})
	}
}
