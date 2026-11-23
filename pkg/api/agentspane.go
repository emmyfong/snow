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
// AgentList, so this state is empty.
type AgentsState struct {
	Tasks []AgentTasks `json:"tasks,omitempty"`
}

// Kind implements SideState.
func (AgentsState) Kind() string { return PaneAgents }

// Validate implements SideState. AgentsState has no fields to validate.
func (AgentsState) Validate() error { return nil }
