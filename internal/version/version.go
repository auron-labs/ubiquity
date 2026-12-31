// Package version identifies the client executable independently of its wire protocol.
package version

import "strings"

// Full is the release version, which release-please updates.
const Full = "0.1.0" // x-release-please-version

// Major is the X.Y suffix selected by the addversionno preference.
var Major = Full[:strings.LastIndexByte(Full, '.')]
