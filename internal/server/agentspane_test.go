package server

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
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
	if len(state.Tasks) != 0 {
		t.Fatalf("initial agents state %+v is not empty", state)
	}
}

func TestAgentsPanePublishesTasks(t *testing.T) {
	st := &state{}
	tasks := []api.RuntimeTask{{ID: "root", Run: "run-1", Description: "Run tests", State: "running"}}
	chat := &pane{id: 4, chat: &chatPane{snap: api.ChatSnapshot{Runtime: &api.RuntimeInfo{Kind: "claude-code", Tasks: tasks}}}}
	agents := &pane{id: 5, side: &agentsPane{}, sideKind: api.PaneAgents, sideRev: 1}
	sess := &session{windows: []*window{{panes: map[int]*pane{4: chat, 5: agents}}}}

	st.syncAgentsPane(sess)
	state := agents.side.State().(api.AgentsState)
	want := []api.AgentTasks{{Pane: 4, Tasks: tasks}}
	if !reflect.DeepEqual(state.Tasks, want) || agents.sideRev != 2 {
		t.Fatalf("state %+v revision %d, want tasks %+v at revision 2", state, agents.sideRev, want)
	}

	chat.chat.snap.Runtime.Tasks = nil
	st.syncAgentsPane(sess)
	state = agents.side.State().(api.AgentsState)
	if len(state.Tasks) != 0 || agents.sideRev != 3 {
		t.Fatalf("cleared state %+v revision %d, want no tasks at revision 3", state, agents.sideRev)
	}
}

func TestSubtaskStopsOne(t *testing.T) {
	p := &agentsPane{tasks: []api.AgentTasks{{Pane: 4, Tasks: []api.RuntimeTask{
		{ID: "parent", Run: "run-1", Description: "parent", State: "running"},
		{ID: "child", Run: "run-1", Parent: "parent", Description: "child", State: "running"},
		{ID: "sibling", Run: "run-1", Parent: "parent", Description: "sibling", State: "running"},
	}}}}
	action := map[string]string{api.AgentsArgChatPane: "4", api.AgentsArgTask: "child", api.AgentsArgRun: "run-1"}
	in, err := p.stopInput(action)
	if err != nil {
		t.Fatal(err)
	}
	want := api.ChatInput{Pane: 4, Kind: api.ChatInputStopTask, ID: "child", Run: "run-1"}
	if !reflect.DeepEqual(in, want) {
		t.Fatalf("stop input %+v, want only the selected child: %+v", in, want)
	}

	p.tasks[0].Tasks[1].Run = ""
	action[api.AgentsArgRun] = ""
	if _, err := p.stopInput(action); !errors.Is(err, ErrInvalidAgentTask) {
		t.Fatalf("empty run error %v, want ErrInvalidAgentTask", err)
	}
}

func TestAgentsPaneTaskStateFitsFrame(t *testing.T) {
	groups := make([]api.AgentTasks, 8)
	for pane := range groups {
		groups[pane].Pane = pane + 1
		for task := range 256 {
			groups[pane].Tasks = append(groups[pane].Tasks, api.RuntimeTask{
				ID: fmt.Sprintf("task-%03d-%03d", pane, task), Run: "run-1",
				Description: strings.Repeat("x", 512), State: "completed",
			})
		}
		msg, err := api.NewSidePaneState(pane+1, 1, api.AgentsState{Tasks: []api.AgentTasks{groups[pane]}})
		if err != nil {
			t.Fatal(err)
		}
		if err := api.WriteFrame(io.Discard, msg); err != nil {
			t.Fatalf("one chat's tasks do not fit: %v", err)
		}
	}

	tasks, omitted, err := boundedAgentTasks(groups)
	if err != nil {
		t.Fatal(err)
	}
	if omitted == 0 {
		t.Fatal("expected aggregate state to report omitted tasks")
	}
	msg, err := api.NewSidePaneState(99, 1, api.AgentsState{Tasks: tasks, OmittedTasks: omitted})
	if err != nil {
		t.Fatal(err)
	}
	if err := api.WriteFrame(io.Discard, msg); err != nil {
		t.Fatalf("bounded task state does not fit one frame: %v", err)
	}
	if included := countAgentTasks(tasks); included+omitted != 8*256 {
		t.Fatalf("included %d plus omitted %d task count is not 2048", included, omitted)
	}
}

func TestAgentsPaneClearsTasksWhenChatIsReplaced(t *testing.T) {
	st := &state{}
	chat := &pane{id: 4, chat: &chatPane{profile: "claude", snap: api.ChatSnapshot{Runtime: &api.RuntimeInfo{
		Kind: "claude-code", Tasks: []api.RuntimeTask{{ID: "old", Run: "old-run", State: "running"}},
	}}}}
	agents := &pane{id: 5, side: &agentsPane{}, sideKind: api.PaneAgents, sideRev: 1}
	sess := &session{windows: []*window{{panes: map[int]*pane{4: chat, 5: agents}}}}
	st.syncAgentsPane(sess)
	if got := agents.side.State().(api.AgentsState).Tasks; len(got) != 1 || got[0].Tasks[0].ID != "old" {
		t.Fatalf("initial task state = %+v, want old task", got)
	}

	st.replaceChatSnapshot(sess, chat, nil, api.ChatSnapshot{Runtime: &api.RuntimeInfo{Kind: "claude-code"}}, "/work")
	if got := agents.side.State().(api.AgentsState).Tasks; len(got) != 0 {
		t.Fatalf("replacement retained old task state: %+v", got)
	}
}

func countAgentTasks(groups []api.AgentTasks) int {
	count := 0
	for _, group := range groups {
		count += len(group.Tasks)
	}
	return count
}
