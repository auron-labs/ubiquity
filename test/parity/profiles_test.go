package parity

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestProfileSelection(t *testing.T) {
	for _, mode := range []string{"explicit-key", "automatic-key", "default-key", "no-selection", "quit", "EOF", "bad-key", "duplicate-key", "skip-malformed", "too-many", "no-profiles", "buffered-directions", "explicit-roots", "explicit-profile", "duplicate-roots", "profile-first-roots", "default-without-i", "no-roots", "one-root", "reserved-next-key", "reserved-zero-key", "ignored-profile-files", "too-many-positionals", "empty-profile-name", "profile-filename", "extensionless-profile", "existing-name-precedence"} {
		for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
			t.Run(mode+"/"+engine.name, func(t *testing.T) {
				base := t.TempDir()
				a, b, state := filepath.Join(base, "a"), filepath.Join(base, "b"), filepath.Join(base, "state")
				for _, dir := range []string{a, b, state} {
					must(t, os.MkdirAll(dir, 0o700))
				}
				profileName, key := "chooser", "7"
				if mode == "empty-profile-name" {
					profileName = ""
				}
				if mode == "automatic-key" || mode == "default-key" || mode == "too-many" {
					key = ""
				}
				if mode == "default-key" || mode == "too-many" || mode == "default-without-i" {
					profileName = "default"
				}
				if mode == "bad-key" || mode == "explicit-profile" {
					key = "10"
				}
				writeProfile := func(name, key string) {
					reference := "root = @A\nroot = @B\nlabel = Parity profile label\n"
					port := "roots = new Listing {\n\"@A\"\n\"@B\"\n}\nlabel = \"Parity profile label\"\n"
					if mode == "profile-first-roots" {
						reference, port = "label = Parity profile label\n", "label = \"Parity profile label\"\n"
					}
					if mode == "one-root" {
						reference, port = "root = @A\nlabel = Parity profile label\n", "roots = new Listing {\n\"@A\"\n}\nlabel = \"Parity profile label\"\n"
					}
					if key != "" {
						reference += "key = " + key + "\n"
						port += "key = " + strconv.Quote(key) + "\n"
					}
					prepareProfiles(t, &ProfileFixture{Reference: reference, Port: port}, a, b, state)
					if name != "default" {
						for _, ext := range []string{"prf", "pkl"} {
							must(t, os.Rename(filepath.Join(state, "default."+ext), filepath.Join(state, name+"."+ext)))
						}
					}
				}
				if mode != "no-profiles" && mode != "no-roots" {
					writeProfile(profileName, key)
				}
				if mode == "duplicate-key" {
					writeProfile("second", "7")
				}
				if mode == "reserved-next-key" {
					writeProfile("alpha", "")
					writeProfile("beta", "1")
					writeProfile("gamma", "")
					profileName = "gamma"
				}
				if mode == "reserved-zero-key" {
					writeProfile("alpha", "0")
					writeProfile("zeta", "")
					profileName = "zeta"
				}
				if mode == "ignored-profile-files" {
					for _, name := range []string{".#locked", ".unison.temporary"} {
						for _, ext := range []string{"prf", "pkl"} {
							must(t, os.WriteFile(filepath.Join(state, name+"."+ext), []byte("invalid profile\n"), 0o600))
						}
					}
				}
				if mode == "skip-malformed" {
					must(t, os.WriteFile(filepath.Join(state, "broken.prf"), []byte("not a preference line\n"), 0o600))
					must(t, os.WriteFile(filepath.Join(state, "broken.pkl"), []byte("not pkl (\n"), 0o600))
				}
				if mode == "too-many" {
					for i := 0; i < 10; i++ {
						writeProfile(fmt.Sprintf("extra%02d", i), "")
					}
					writeProfile("default", "")
				}
				flags := []string{"-batch", "-ui", "text", "-dumbtty", "-i"}
				input, want := "7\n", 0
				switch mode {
				case "automatic-key":
					input = "0\n"
				case "reserved-next-key":
					input = "2\n"
				case "reserved-zero-key":
					input = "0\n"
				case "default-key":
					input = "d\n"
				case "no-selection":
					input = "\n"
				case "quit":
					input, want = "q\n", 3
				case "EOF":
					input, want = "", 3
				case "bad-key", "duplicate-key":
					want = 3
				case "too-many", "no-profiles":
					input = ""
					if mode == "no-profiles" {
						flags = append(flags, "-root", a, "-root", b)
					}
				case "no-roots":
					input, want = "", 1
				case "empty-profile-name":
					flags, input = append(flags, "-root", a, "-root", b), ""
					applyOp(t, a, FileOp{Op: "write", Path: "f", Data: "fallback roots"})
				case "one-root":
					want = 3
				case "duplicate-roots":
					flags = append(flags, "-root", a, "-root", b)
					want = 3
				case "profile-first-roots":
					flags, input = append([]string{"chooser", a, b}, flags...), ""
				case "default-without-i":
					flags, input = []string{"-batch", "-ui", "text", "-dumbtty"}, ""
				case "buffered-directions":
					applyOp(t, a, FileOp{Op: "write", Path: "f", Data: "left"})
					applyOp(t, b, FileOp{Op: "write", Path: "f", Data: "right"})
					flags = append(flags, "-batch=false")
					input = "7\ny>y\n"
				case "explicit-roots":
					flags, input = append([]string{a, b}, flags...), ""
				case "explicit-profile":
					flags, input = append([]string{"chooser"}, flags...), ""
				case "profile-filename", "extensionless-profile", "existing-name-precedence":
					ext := "pkl"
					if engine.name == "reference" {
						ext = "prf"
					}
					argument := "chooser." + ext
					if mode != "profile-filename" {
						argument = "chooser-config"
						if mode == "existing-name-precedence" {
							argument = "chooser"
						}
						must(t, os.Rename(filepath.Join(state, "chooser."+ext), filepath.Join(state, argument)))
					}
					if mode == "existing-name-precedence" {
						f, err := os.OpenFile(filepath.Join(state, argument), os.O_APPEND|os.O_WRONLY, 0)
						must(t, err)
						force := "force = " + strconv.Quote(a) + "\n"
						if engine.name == "reference" {
							force = "force = " + a + "\n"
						}
						_, err = f.WriteString(force)
						must(t, err)
						must(t, f.Close())
						writeProfile("chooser", "7")
						f, err = os.OpenFile(filepath.Join(state, "chooser."+ext), os.O_APPEND|os.O_WRONLY, 0)
						must(t, err)
						force = "force = " + strconv.Quote(b) + "\n"
						if engine.name == "reference" {
							force = "force = " + b + "\n"
						}
						_, err = f.WriteString(force)
						must(t, err)
						must(t, f.Close())
						applyOp(t, a, FileOp{Op: "write", Path: "f", Data: "extensionless"})
						applyOp(t, b, FileOp{Op: "write", Path: "f", Data: "with suffix"})
					}
					flags, input = append([]string{argument}, flags...), ""
				case "too-many-positionals":
					flags, input, want = append([]string{"chooser", a, b, "extra"}, flags...), "", 1
				}
				output, code := runCLI(t, engine.bin, state, flags, input)
				if code != want {
					t.Fatalf("exit=%d want %d\n%s", code, want, output)
				}
				contains := func(text string) {
					if !strings.Contains(output, text) {
						t.Errorf("missing %q\n%s", text, output)
					}
				}
				switch mode {
				case "no-selection":
					contains("No profile selected")
				case "bad-key":
					contains("single digit")
				case "duplicate-key":
					contains("already bound")
				case "too-many":
					contains("too many profiles")
				case "explicit-roots", "explicit-profile", "no-profiles", "profile-first-roots", "default-without-i", "no-roots", "too-many-positionals", "empty-profile-name", "profile-filename", "extensionless-profile", "existing-name-precedence":
					if strings.Contains(output, "Available profiles") {
						t.Errorf("unexpected chooser\n%s", output)
					}
				case "quit", "EOF":
					contains("Select a profile")
				case "duplicate-roots":
					contains("Wrong number of roots")
				case "one-root":
					if engine.name == "reference" {
						contains(`Failure("hd")`)
					} else {
						contains("Wrong number of roots")
					}
				default:
					contains("Profile " + profileName + " selected")
					contains("Parity profile label")
				}
				if mode == "skip-malformed" {
					contains("Skipping file with error")
				}
				if mode == "ignored-profile-files" && strings.Contains(output, "Skipping file with error") {
					t.Errorf("scanned lock/temporary profile files\n%s", output)
				}
				if mode == "buffered-directions" {
					checkFiles(t, []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "left"}, {Side: 2, Path: "f", Kind: "file", Data: "left"}}, a, b, state)
				}
				if mode == "empty-profile-name" {
					checkFiles(t, []FileCheck{{Side: 2, Path: "f", Kind: "file", Data: "fallback roots"}}, a, b, state)
				}
				if mode == "existing-name-precedence" {
					checkFiles(t, []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "extensionless"}, {Side: 2, Path: "f", Kind: "file", Data: "extensionless"}}, a, b, state)
				}
			})
		}
	}
}
