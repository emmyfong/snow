package api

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

// Validate implements SideState.
func (s AgentsState) Validate() error {
	if s.OmittedTasks < 0 {
		return ErrInvalidSidePane
	}
	return nil
}
