package prop

import (
	"os"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
)

func TestVerifyRespectsSyncedPermissionMask(t *testing.T) {
	target := &replica.Local{RootPath: t.TempDir()}
	path := target.Abs("f")
	if err := os.WriteFile(path, []byte("preserve me"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := target.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	info.Fp, err = target.Fingerprint(path)
	if err != nil {
		t.Fatal(err)
	}
	info.PermMask = 0o777
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Verify(target, path, "f", info, &scan.Options{PS: core.PropsSync{PermMask: 0o777}}); err == nil {
		t.Fatal("approved changed synchronized permissions")
	}
	info.PermMask = 0
	if err := Verify(target, path, "f", info, &scan.Options{}); err != nil {
		t.Fatalf("rejected unsynchronized permissions: %v", err)
	}
}
