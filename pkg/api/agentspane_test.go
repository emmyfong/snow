package api

import (
	"encoding/json"
	"errors"
	"strings"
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

func TestAgentsStateValidateBounds(t *testing.T) {
	big := strings.Repeat("x", MaxFrameSize)
	tests := []struct {
		name string
		s    AgentsState
		ok   bool
	}{
		{"valid pane", AgentsState{Tasks: []AgentTasks{{Pane: 1, Tasks: []RuntimeTask{{ID: "a", State: "running"}}}}}, true},
		{"pane zero", AgentsState{Tasks: []AgentTasks{{Pane: 0}}}, false},
		{"oversized", AgentsState{Tasks: []AgentTasks{{Pane: 1, Tasks: []RuntimeTask{{ID: "a", Description: big}}}}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.s.Validate()
			if (err == nil) != tt.ok || (err != nil && !errors.Is(err, ErrInvalidSidePane)) {
				t.Fatalf("Validate() = %v, want ok %v", err, tt.ok)
			}
		})
	}
}

func TestRuntimeTaskTerminal(t *testing.T) {
	tests := []struct {
		state    string
		terminal bool
		canStop  bool
	}{
		{"running", false, true},
		{"", false, true},
		{"stopping", false, false},
		{"completed", true, false},
		{"failed", true, false},
		{"killed", true, false},
		{"stopped", true, false},
	}
	for _, tt := range tests {
		task := RuntimeTask{ID: "t", Run: "run-1", State: tt.state}
		if got := task.Terminal(); got != tt.terminal {
			t.Errorf("Terminal(%q) = %v, want %v", tt.state, got, tt.terminal)
		}
		if got := task.CanStop(); got != tt.canStop {
			t.Errorf("CanStop(%q) = %v, want %v", tt.state, got, tt.canStop)
		}
	}
	if (RuntimeTask{ID: "t", State: "running"}).CanStop() {
		t.Error("CanStop without a run identity = true, want false")
	}
}
