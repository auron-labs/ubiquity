package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCaseInsensitiveReplicaNames(t *testing.T) {
	for _, nested := range []bool{false, true} {
		t.Run(map[bool]string{false: "file", true: "nested"}[nested], func(t *testing.T) {
			a, b, st := setup(t)
			left, right := "Foo", "foo"
			if nested {
				left, right = "Dir/Foo", "dir/foo"
			}
			writeFile(t, filepath.Join(a, left), "same")
			writeFile(t, filepath.Join(b, right), "same")
			ov := map[string]string{"ignorecase": "true"}
			if code, out := runSync(t, a, b, st, ov); code != 0 {
				t.Fatalf("seed %d: %s", code, out)
			}
			writeFile(t, filepath.Join(a, left), "left edit")
			if code, out := runSync(t, a, b, st, ov); code != 0 {
				t.Fatalf("update %d: %s", code, out)
			}
			if got := readFile(t, filepath.Join(b, right)); got != "left edit" {
				t.Fatalf("wrong destination: %q", got)
			}
			if left != right {
				if _, err := os.Lstat(filepath.Join(b, left)); !os.IsNotExist(err) {
					t.Fatal("duplicate differently cased name created")
				}
			}
			if err := os.Rename(filepath.Join(a, left), filepath.Join(a, filepath.Dir(left), "fOO")); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(b, right), "right edit")
			if code, out := runSync(t, a, b, st, ov); code != 0 {
				t.Fatalf("case-only rename %d: %s", code, out)
			}
			if got := readFile(t, filepath.Join(a, filepath.Dir(left), "fOO")); got != "right edit" {
				t.Fatal(got)
			}
			os.Remove(filepath.Join(a, filepath.Dir(left), "fOO"))
			writeFile(t, filepath.Join(a, "keep"), "keep")
			writeFile(t, filepath.Join(b, "keep"), "keep")
			ov["confirmbigdel"] = "false"
			if code, out := runSync(t, a, b, st, ov); code != 0 {
				t.Fatalf("delete %d: %s", code, out)
			}
			if _, err := os.Stat(filepath.Join(b, right)); !os.IsNotExist(err) {
				t.Fatal("case-insensitive deletion lost")
			}
		})
	}
}

func TestCaseInsensitiveNameConflictsPreserveBothSides(t *testing.T) {
	a, b, st := setup(t)
	writeFile(t, filepath.Join(a, "Foo"), "left")
	writeFile(t, filepath.Join(b, "foo"), "right")
	if code, out := runSync(t, a, b, st, map[string]string{"ignorecase": "true"}); code != 1 {
		t.Fatalf("want conflict: %d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(a, "foo")); !os.IsNotExist(err) {
		t.Fatal("duplicate created on A")
	}
	if _, err := os.Stat(filepath.Join(b, "Foo")); !os.IsNotExist(err) {
		t.Fatal("duplicate created on B")
	}
}

func TestCaseInsensitiveLocalCollisionIsProblem(t *testing.T) {
	a, b, st := setup(t)
	writeFile(t, filepath.Join(a, "Foo"), "one")
	writeFile(t, filepath.Join(a, "foo"), "two")
	if code, out := runSync(t, a, b, st, map[string]string{"ignorecase": "true"}); code != 1 {
		t.Fatalf("want collision problem: %d %s", code, out)
	}
	entries, err := os.ReadDir(b)
	if err != nil || len(entries) != 0 {
		t.Fatalf("collision propagated: %v %v", entries, err)
	}
}

func TestCaseInsensitiveRequestedDirectory(t *testing.T) {
	a, b, st := setup(t)
	writeFile(t, filepath.Join(a, "Dir/f"), "base")
	writeFile(t, filepath.Join(b, "dir/f"), "base")
	ov := map[string]string{"ignorecase": "true"}
	if code, out := runSync(t, a, b, st, ov); code != 0 {
		t.Fatal(code, out)
	}
	writeFile(t, filepath.Join(a, "Dir/f"), "scoped update")
	ov["path"] = "DIR"
	if code, out := runSync(t, a, b, st, ov); code != 0 {
		t.Fatalf("case-insensitive path %d: %s", code, out)
	}
	if readFile(t, filepath.Join(b, "dir/f")) != "scoped update" {
		t.Fatal("scoped update missing")
	}
}

func TestCaseInsensitiveDirectoryCollisionCoversChildren(t *testing.T) {
	a, b, st := setup(t)
	writeFile(t, filepath.Join(a, "Foo/x"), "one")
	writeFile(t, filepath.Join(a, "foo/y"), "two")
	if code, out := runSync(t, a, b, st, map[string]string{"ignorecase": "true"}); code != 1 {
		t.Fatalf("want collision problem: %d %s", code, out)
	}
	entries, err := os.ReadDir(b)
	if err != nil || len(entries) != 0 {
		t.Fatalf("children below colliding dirs propagated: %v %v", entries, err)
	}
}
