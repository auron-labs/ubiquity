// SPDX-License-Identifier: GPL-3.0-or-later
// Adapted from Unison src/test.ml, Copyright 1999-2020 Benjamin C. Pierce.
// See LICENSE.upstream.
package parity

import (
	"testing"

	"github.com/aaronflorey/unison-rs/internal/selftest"
)

func TestUpstreamMoves(t *testing.T) {
	for _, s := range selftest.Moves() {
		t.Run(s.Name, func(t *testing.T) { localLane.run(t, s) })
	}
}

func TestUpstreamSSHMoves(t *testing.T) {
	for _, s := range selftest.Moves() {
		t.Run(s.Name, func(t *testing.T) { sshLane.run(t, s) })
	}
}
