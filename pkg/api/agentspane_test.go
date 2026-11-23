package api

import (
	"encoding/json"
	"testing"
)

func TestAgentsState(t *testing.T) {
	var state AgentsState
	if state.Kind() != PaneAgents {
		t.Fatalf("Kind() = %q, want %q", state.Kind(), PaneAgents)
	}
	if err := state.Validate(); err != nil {
		t.Fatalf("empty agents state is invalid: %v", err)
	}
}

func TestAgentsStateTasks(t *testing.T) {
	state := AgentsState{Tasks: []AgentTasks{{Pane: 4, Tasks: []RuntimeTask{
		{ID: "root", Run: "run-1", Description: "Run tests", State: "running"},
		{ID: "child", Run: "run-1", Parent: "root", Depth: 1, Description: "Read spec", State: "completed"},
	}}}, OmittedTasks: 2}
	want := `{"tasks":[{"pane":4,"tasks":[{"id":"root","run":"run-1","description":"Run tests","state":"running"},{"id":"child","run":"run-1","depth":1,"parent":"root","description":"Read spec","state":"completed"}]}],"omittedTasks":2}`
	got, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("JSON = %s, want %s", got, want)
	}
}

func TestAgentsStateRejectsNegativeOmittedCount(t *testing.T) {
	if err := (AgentsState{OmittedTasks: -1}).Validate(); err == nil {
		t.Fatal("negative omitted-task count passed validation")
	}
}
