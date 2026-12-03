package api

import (
	"encoding/json"
	"fmt"
)

// PaneAgents is the agents pane: a live list of the session's agents.
const PaneAgents = "agents"

// AgentsActStopTask stops one runtime task and its descendants.
const AgentsActStopTask = "stop-task"

// Agent task stop arguments use these names in SidePaneAction.Args.
const (
	AgentsArgChatPane = "chatPane"
	AgentsArgTask     = "task"
	AgentsArgRun      = "run"
)

// AgentTasks is the runtime task list of one chat pane.
type AgentTasks struct {
	Pane  int           `json:"pane"`
	Tasks []RuntimeTask `json:"tasks"`
}

// AgentsState is the state of the agents pane. The live rows come from
// AgentList; this state carries runtime tasks and any tasks omitted to fit a
// protocol frame.
type AgentsState struct {
	Tasks []AgentTasks `json:"tasks,omitempty"`
	// OmittedTasks counts tasks left out to keep this state within its frame budget.
	OmittedTasks int `json:"omittedTasks,omitempty"`
}

// Kind implements SideState.
func (AgentsState) Kind() string { return PaneAgents }

// Validate implements SideState. It rejects a chat pane below 1, a negative
// omitted count, and a state too large for one protocol frame.
func (s AgentsState) Validate() error {
	if s.OmittedTasks < 0 {
		return fmt.Errorf("%w: negative omitted task count", ErrInvalidSidePane)
	}
	for _, g := range s.Tasks {
		if g.Pane < 1 {
			return fmt.Errorf("%w: task group has no chat pane", ErrInvalidSidePane)
		}
	}
	encoded, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("%w: encode agents state: %w", ErrInvalidSidePane, err)
	}
	if len(encoded) > MaxFrameSize-1024 {
		return fmt.Errorf("%w: agents state exceeds the protocol frame limit", ErrInvalidSidePane)
	}
	return nil
}
