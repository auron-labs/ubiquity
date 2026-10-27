package core

import (
	"fmt"
	"os/user"
	"strconv"
)

// IdentityName retains numeric zero and falls back to numeric unknown IDs.
func IdentityName(id int, group bool) string {
	if id <= 0 {
		return ""
	}
	if group {
		if entry, err := user.LookupGroupId(strconv.Itoa(id)); err == nil {
			return entry.Name
		}
	} else {
		if entry, err := user.LookupId(strconv.Itoa(id)); err == nil {
			return entry.Username
		}
	}
	return ""
}

func SameIdentity(a int, an string, b int, bn string) bool {
	if a < 0 || b < 0 {
		return false
	}
	if an != "" || bn != "" {
		return an != "" && an == bn
	}
	return a == b
}

// ResolveIdentity maps names on the destination and rejects non-root names mapping to zero.
func ResolveIdentity(id int, name string, group bool) (int, error) {
	if id < 0 || name == "" {
		return id, nil
	}
	kind, number := "user", ""
	var err error
	if group {
		kind = "group"
		var entry *user.Group
		entry, err = user.LookupGroup(name)
		if err == nil {
			number = entry.Gid
		}
	} else {
		var entry *user.User
		entry, err = user.Lookup(name)
		if err == nil {
			number = entry.Uid
		}
	}
	if err != nil {
		return -1, fmt.Errorf("No %s %s: %w", kind, name, err)
	}
	resolved, err := strconv.Atoi(number)
	if err != nil || resolved < 0 {
		return -1, fmt.Errorf("invalid %s ID %q for %s", kind, number, name)
	}
	if resolved == 0 {
		return -1, fmt.Errorf("Trying to map the non-root %s %s to %s 0", kind, name, kind)
	}
	return resolved, nil
}
