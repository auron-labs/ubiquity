// Code generated from Pkl module `unison_rs.Profile`. DO NOT EDIT.
package tristate

import (
	"encoding"
	"fmt"
)

// Tri-state preference: "default" defers to built-in resolution
// (Unison's `createBoolWithDefault`; accepts true/false/default).
type TriState string

const (
	Default TriState = "default"
	True    TriState = "true"
	False   TriState = "false"
)

// String returns the string representation of TriState
func (rcv TriState) String() string {
	return string(rcv)
}

var _ encoding.BinaryUnmarshaler = new(TriState)

// UnmarshalBinary implements encoding.BinaryUnmarshaler for TriState.
func (rcv *TriState) UnmarshalBinary(data []byte) error {
	switch str := string(data); str {
	case "default":
		*rcv = Default
	case "true":
		*rcv = True
	case "false":
		*rcv = False
	default:
		return fmt.Errorf(`illegal: "%s" is not a valid TriState`, str)
	}
	return nil
}
