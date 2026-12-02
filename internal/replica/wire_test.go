package replica

import (
	"reflect"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/xattr"
)

func TestWireOptionsRoundTrip(t *testing.T) {
	compiled, err := xattr.Compile(xattr.Specs{Enabled: true, Ignore: []string{"Name a"}, IgnoreNot: []string{"Name b"}, IgnoreCase: true, Latin1: true})
	if err != nil {
		t.Fatal(err)
	}
	ps := core.PropsSync{Xattrs: true, PermMask: 0o7777, Times: true, Owner: true, Group: true, NumericIDs: true}
	scanOpts := WireScanOpts{
		Xattrs: compiled.Specs, PS: ps, Case: core.CaseInsensitive,
		AllowMissingRoot: true, IgnoreInodeNumbers: true, LinksOff: true, PathPrefix: "d",
		Ignore: []string{"Path x"}, IgnoreNot: []string{"Path y"}, Follow: []string{"Path z"},
	}
	propOpts := WirePropOpts{Xattrs: compiled.Specs, PS: ps, DontChmod: true}
	requirePopulated(t, reflect.ValueOf(scanOpts), "WireScanOpts")
	requirePopulated(t, reflect.ValueOf(propOpts), "WirePropOpts")

	s, err := ScanOptsFromWire(scanOpts)
	if err != nil {
		t.Fatal(err)
	}
	if got := ScanOptsToWire(s); !reflect.DeepEqual(got, scanOpts) {
		t.Fatalf("scan options changed:\n%+v\n%+v", got, scanOpts)
	}
	if !s.Ignore.Test("x") || !s.IgnoreNot.Test("y") || !s.Follow.Test("z") {
		t.Fatal("matchers not recompiled")
	}
	p, err := PropOptsFromWire(propOpts)
	if err != nil {
		t.Fatal(err)
	}
	if got := PropOptsToWire(p); !reflect.DeepEqual(got, propOpts) {
		t.Fatalf("property options changed:\n%+v\n%+v", got, propOpts)
	}
}

// requirePopulated fails for any zero leaf field, so a field added to the
// options must also be added to this test and to the converters.
func requirePopulated(t *testing.T, v reflect.Value, path string) {
	t.Helper()
	if v.Kind() == reflect.Struct {
		for i := range v.NumField() {
			requirePopulated(t, v.Field(i), path+"."+v.Type().Field(i).Name)
		}
		return
	}
	if v.IsZero() {
		t.Errorf("%s is not populated", path)
	}
}
