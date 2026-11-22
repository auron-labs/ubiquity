// SPDX-License-Identifier: GPL-3.0-or-later
// Adapted from Unison src/test.ml, Copyright 1999-2020 Benjamin C. Pierce.
// See LICENSE.upstream.
package parity

import (
	"testing"

	"github.com/aaronflorey/unison-rs/internal/testcases"
)

func upstreamMoveScenarios() []Scenario {
	return testcases.Moves()
}

func TestUpstreamMoves(t *testing.T) {
	for _, s := range upstreamMoveScenarios() {
		t.Run(s.Name, func(t *testing.T) { Run(t, s) })
	}
}

func TestUpstreamSSHMoves(t *testing.T) {
	for _, s := range upstreamMoveScenarios() {
		t.Run(s.Name, func(t *testing.T) { RunSSH(t, s) })
	}
}
