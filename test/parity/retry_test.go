package parity

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestFailedPathRetry(t *testing.T) {
	for _, tc := range []struct {
		name, retry              string
		failures, attempts, code int
	}{
		{"zero", "0", 99, 1, 2},
		{"once", "1", 1, 3, 0},
		{"bounded", "2", 99, 5, 2},
		{"negative", "-1", 2, 4, 0},
		{"scoped", "1", 1, 2, 0},
	} {
		for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
			t.Run(tc.name+"/"+engine.name, func(t *testing.T) {
				base := t.TempDir()
				a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
				for _, dir := range []string{a, b, state} {
					must(t, os.Mkdir(dir, 0o700))
				}
				payload := "payload must remain intact"
				must(t, os.WriteFile(filepath.Join(b, "payload"), []byte(payload), 0o644))
				counter, script := filepath.Join(state, "attempts"), filepath.Join(state, "retry-copy")
				q := func(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'" }
				program := fmt.Sprintf(`#!/bin/sh
counter=%s
n=0
if [ -f "$counter" ]; then n=$(cat "$counter"); fi
n=$((n+1))
printf '%%s' "$n" > "$counter"
if [ "$n" -le %d ]; then
  printf 'created after first scan' > %s
  exit 1
fi
source=$1
case $source in localhost:*) source=${source#localhost:} ;; esac
exec cp "$source" "$2"
`, q(counter), tc.failures, q(filepath.Join(b, "late")))
				must(t, os.WriteFile(script, []byte(program), 0o700))
				uri := "ssh://localhost/" + b
				if engine.name == "port" {
					uri = "ssh://localhost" + b
				}
				flags := []string{"-copyprog", script, "-copyprogrest", script, "-copythreshold", "0", "-retry", tc.retry}
				if tc.name == "scoped" {
					flags = append(flags, "-path", "payload")
				}
				out, code := runOneSSH(t, engine.bin, a, uri, state, engine.bin, flags)
				if code != tc.code {
					t.Errorf("exit %d want %d: %s", code, tc.code, out)
				}
				data, err := os.ReadFile(counter)
				must(t, err)
				if string(data) != strconv.Itoa(tc.attempts) {
					t.Errorf("attempts %q want %d: %s", data, tc.attempts, out)
				}
				late, lateErr := os.ReadFile(filepath.Join(a, "late"))
				if tc.code == 0 && tc.name != "scoped" {
					if lateErr != nil || string(late) != "created after first scan" {
						t.Errorf("retry did not rescan the configured scope: %q %v", late, lateErr)
					}
				} else if !os.IsNotExist(lateErr) {
					t.Errorf("failed attempts installed the later file: %q %v", late, lateErr)
				}
				data, err = os.ReadFile(filepath.Join(b, "payload"))
				must(t, err)
				if string(data) != payload {
					t.Fatal("failed copy changed source data")
				}
				data, err = os.ReadFile(filepath.Join(a, "payload"))
				if tc.code == 0 {
					if err != nil || string(data) != payload {
						t.Errorf("retry did not install complete payload: %q %v", data, err)
					}
				} else if !os.IsNotExist(err) {
					t.Errorf("failed attempts replaced the final file: %q %v", data, err)
				}
			})
		}
	}
}
