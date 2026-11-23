package api

import "testing"

func TestAgentsState(t *testing.T) {
	var state AgentsState
	if state.Kind() != PaneAgents {
		t.Fatalf("Kind() = %q, want %q", state.Kind(), PaneAgents)
	}
	if err := state.Validate(); err != nil {
		t.Fatalf("empty agents state is invalid: %v", err)
	}
}
