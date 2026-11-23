package server

import (
	"fmt"

	"github.com/emmyfong/snow/pkg/api"
)

// agentsKind is the session's live list of agents.
func agentsKind() sideKind {
	return sideKind{Name: api.PaneAgents, Title: "Agents", Open: func(sideContext) (sidePane, error) {
		return agentsPane{}, nil
	}}
}

type agentsPane struct{}

func (agentsPane) State() api.SideState { return api.AgentsState{} }

func (agentsPane) Act(action string, _ map[string]string) error {
	return fmt.Errorf("the agents pane has no action %q", action)
}

func (agentsPane) Close() error { return nil }
