package api

// PaneAgents is the agents pane: a live list of the session's agents.
const PaneAgents = "agents"

// AgentsState is the state of the agents pane. The live rows come from
// AgentList, so this state is empty.
type AgentsState struct{}

// Kind implements SideState.
func (AgentsState) Kind() string { return PaneAgents }

// Validate implements SideState. AgentsState has no fields to validate.
func (AgentsState) Validate() error { return nil }
