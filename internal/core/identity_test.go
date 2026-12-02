package core

import (
	"fmt"
	"os"
	"os/user"
	"testing"
)

func TestIdentityVariants(t *testing.T) {
	for _, tc := range []struct {
		a    int
		an   string
		b    int
		bn   string
		same bool
	}{
		{1000, "alice", 1001, "alice", true},
		{1000, "alice", 1000, "bob", false},
		{1000, "alice", 1000, "", false},
		{1000, "", 1000, "", true},
		{-1, "", -1, "", false},
	} {
		if got := SameIdentity(tc.a, tc.an, tc.b, tc.bn); got != tc.same {
			t.Errorf("%+v: %v", tc, got)
		}
	}
	for _, group := range []bool{false, true} {
		if got := IdentityName(2147483646, group); got != "" {
			t.Fatalf("unknown ID did not retain numeric fallback: %q", got)
		}
		if IdentityName(0, group) != "" || IdentityName(-1, group) != "" {
			t.Fatal("zero or ignored ID acquired name")
		}
		if got, err := ResolveIdentity(-1, "irrelevant", group); err != nil || got != -1 {
			t.Fatal(got, err)
		}
		if got, err := ResolveIdentity(123, "", group); err != nil || got != 123 {
			t.Fatal(got, err)
		}
		if _, err := ResolveIdentity(123, "unison-missing-account-9b87c0", group); err == nil {
			t.Fatal("unknown name accepted")
		}
		t.Run(fmt.Sprintf("group=%v/zero", group), func(t *testing.T) {
			rootName := ""
			if group {
				if entry, err := user.LookupGroupId("0"); err == nil {
					rootName = entry.Name
				}
			} else if entry, err := user.LookupId("0"); err == nil {
				rootName = entry.Username
			}
			if rootName == "" {
				t.Skip("no account database entry for ID 0")
			}
			if _, err := ResolveIdentity(123, rootName, group); err == nil {
				t.Fatal("named identity mapped to zero")
			}
		})
		t.Run(fmt.Sprintf("group=%v/current", group), func(t *testing.T) {
			id := os.Getuid()
			if group {
				id = os.Getgid()
			}
			name := IdentityName(id, group)
			if name == "" {
				t.Skip("no account database entry for the current ID")
			}
			if got, err := ResolveIdentity(id, name, group); err != nil || got != id {
				t.Fatal(got, err)
			}
		})
	}
}
