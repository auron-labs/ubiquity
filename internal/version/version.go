// Package version identifies the client executable independently of its wire protocol.
package version

import "strings"

const Full = "0.1.0"

// Major is the X.Y suffix selected by the addversionno preference.
func Major() string { return strings.Join(strings.Split(Full, ".")[:2], ".") }
