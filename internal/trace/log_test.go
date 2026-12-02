package trace

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestChannelsAndAppend(t *testing.T) {
	dir := t.TempDir()
	var console bytes.Buffer
	l := New(dir, &console)
	t.Cleanup(l.Close)
	l.Configure(Config{Enabled: false, Filename: "actions"})
	if err := l.Log("visible\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "actions")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	l.Configure(Config{Enabled: true, Filename: "actions", Silent: true})
	if err := l.Log("silent\n"); err != nil {
		t.Fatal(err)
	}
	l.Configure(Config{Enabled: true, Filename: "actions", Terse: true})
	if err := l.Verbose("verbose\n"); err != nil {
		t.Fatal(err)
	}
	if err := l.Color("\x1b[31mred\x1b[0m\n"); err != nil {
		t.Fatal(err)
	}
	if got := console.String(); got != "visible\n\x1b[31mred\x1b[0m\n" {
		t.Fatalf("console %q", got)
	}
	data, err := os.ReadFile(filepath.Join(dir, "actions"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "silent\nverbose\nred\n" {
		t.Fatalf("log %q", data)
	}
	st, err := os.Stat(filepath.Join(dir, "actions"))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %o", st.Mode().Perm())
	}
	l.Close()
	l = New(dir, nil)
	defer l.Close()
	l.Configure(Config{Enabled: true, Filename: "actions"})
	if err := l.Only("appended\n"); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(filepath.Join(dir, "actions"))
	if !strings.HasSuffix(string(data), "red\nappended\n") {
		t.Fatalf("append %q", data)
	}
}

func TestRotation(t *testing.T) {
	for _, absolute := range []bool{false, true} {
		t.Run(map[bool]string{false: "relative", true: "absolute"}[absolute], func(t *testing.T) {
			dir := t.TempDir()
			name := "actions"
			path := filepath.Join(dir, name)
			if absolute {
				name = path
			}
			l := New(dir, nil)
			defer l.Close()
			l.Configure(Config{Enabled: true, Filename: name})
			if err := l.Only("before\n"); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(path, path+".old"); err != nil {
				t.Fatal(err)
			}
			if err := l.Only("after\n"); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path + ".old")
			if err != nil {
				t.Fatal(err)
			}
			want := "before\n"
			if absolute {
				want += "after\n"
			}
			if string(data) != want {
				t.Fatalf("old file %q, want %q", data, want)
			}
			if absolute {
				if err := syscall.Kill(os.Getpid(), syscall.SIGUSR1); err != nil {
					t.Fatal(err)
				}
				// The signal is handled asynchronously: write until a message
				// lands in a newly opened file.
				deadline := time.Now().Add(3 * time.Second)
				for {
					if err := l.Only("rotated\n"); err != nil {
						t.Fatal(err)
					}
					if _, err := os.Stat(path); err == nil {
						break
					}
					if time.Now().After(deadline) {
						t.Fatal("SIGUSR1 did not reopen the log")
					}
					time.Sleep(time.Millisecond)
				}
			}
			data, err = os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			want = "after\n"
			if absolute {
				want = "rotated\n"
			}
			if string(data) != want {
				t.Fatalf("new file %q, want %q", data, want)
			}
		})
	}
}

func TestRelativeStateDirRotation(t *testing.T) {
	t.Chdir(t.TempDir())
	l := New(".", nil)
	defer l.Close()
	if err := l.Only("before\n"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename("unison.log", "old.log"); err != nil {
		t.Fatal(err)
	}
	if err := l.Only("after\n"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("unison.log")
	if err != nil || string(data) != "after\n" {
		t.Fatalf("relative state rotation: %q %v", data, err)
	}
}

func TestOpenFailureAndIgnoredWriteFailure(t *testing.T) {
	l := New(t.TempDir(), nil)
	defer l.Close()
	l.Configure(Config{Enabled: true, Filename: "missing/actions"})
	if err := l.Only("message"); err == nil {
		t.Fatal("missing parent accepted")
	}
	l.Configure(Config{Enabled: true, Filename: "/dev/full"})
	if err := l.Only("message"); err != nil {
		t.Fatalf("write failure must be ignored: %v", err)
	}
}

func TestStartupOnceAndRawRoots(t *testing.T) {
	dir := t.TempDir()
	l := New(dir, nil)
	defer l.Close()
	for range 2 {
		if err := l.Start([]string{"./a", "ssh://alias/b"}); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "unison.log"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(data), "log started at") != 1 || !strings.Contains(string(data), "Roots:\n  ./a\n  ssh://alias/b\n\n") {
		t.Fatalf("startup %q", data)
	}
}
