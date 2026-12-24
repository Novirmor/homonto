// Package statetest loads managed state for test fixtures.
package statetest

import (
	"testing"

	"github.com/Novirmor/homonto/internal/state"
)

// Load fails at the fixture setup site rather than returning a nil state.
func Load(t testing.TB, dir string) *state.State {
	t.Helper()
	st, err := state.Load(dir)
	if err != nil {
		t.Fatalf("load test state from %s: %v", dir, err)
	}
	return st
}
