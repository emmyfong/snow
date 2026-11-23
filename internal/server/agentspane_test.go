package server

import (
	"testing"

	"github.com/emmyfong/snow/internal/apitest"
	"github.com/emmyfong/snow/pkg/api"
)

func TestAgentsPaneSide(t *testing.T) {
	s := newTestServer(t)
	c := connect(t, s, 100, 30)
	c.Send(&api.Attach{Session: "agents", Create: true})
	first := shownPanes(nextLayout(t, c, func(*api.Layout) bool { return true }))[0].ID
	if _, err := apitest.Reply[*api.PaneKinds](c); err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, kind := range c.Kinds() {
		if kind.Name == api.PaneAgents && kind.Title == "Agents" {
			found = true
		}
	}
	if !found {
		t.Fatalf("pane kinds %+v do not include Agents", c.Kinds())
	}
	pane := openSidePane(t, c, first, api.PaneAgents, func(state *api.SidePaneState) bool { return state.Rev == 1 })
	var state api.AgentsState
	if err := api.DecodeSideState(c.Side(pane), &state); err != nil {
		t.Fatalf("decode initial agents state: %v", err)
	}
	if state != (api.AgentsState{}) {
		t.Fatalf("initial agents state %+v is not empty", state)
	}
}
