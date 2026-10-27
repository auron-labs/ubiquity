package parity

import (
	"strings"
	"testing"
)

func TestRejectPrivateOptions(t *testing.T) {
	for _, option := range []string{
		"links-aux=true", "rsrc-aux=true", "unicodeenc=true", "unicodeEnc=true",
		"unicodecs=true", "unicodeCS=true", "somehostisinsensitive=true",
		"someHostIsInsensitive=true", "somehostisrunningwindows=true",
		"someHostIsRunningWindows=true", "allhostsarerunningwindows=true",
		"allHostsAreRunningWindows=true", "rootsname=x", "watchinterval=1",
		"retrydelay=1", "maxdelay=1", "numericids2=true",
	} {
		for _, engine := range []struct{ name, bin string }{{"reference", refBin(t)}, {"port", goBin(t)}} {
			t.Run(option+"/"+engine.name, func(t *testing.T) {
				out, code := runCLI(t, engine.bin, t.TempDir(), []string{"-" + option, "-version"})
				if code != 2 || !strings.Contains(out, "unknown option") {
					t.Fatalf("exit %d want unknown-option refusal (2): %s", code, out)
				}
			})
		}
	}
}
