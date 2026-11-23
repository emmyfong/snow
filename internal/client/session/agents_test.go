package session

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/pkg/api"
)

// boardAgents lists two agents of session api, in windows 1 and 2, and
// one of session web.
func boardAgents(reviewer string) *api.AgentList {
	now := fixedClock()
	return &api.AgentList{Agents: []api.AgentInfo{
		{Session: "api", Window: 1, WindowName: "dev", Pane: 2, Kind: api.AgentKindClaudeCode, State: api.AgentWorking, Since: now},
		{Session: "api", Window: 2, WindowName: "review", Pane: 7, Kind: api.AgentKindClaudeCode, State: reviewer, Since: now},
		{Session: "web", Window: 0, WindowName: "elsewhere", Pane: 9, Kind: api.AgentKindChat, State: api.AgentIdle, Since: now},
	}}
}

// openBoard presses Ctrl+b w.
func openBoard(m *Model) tea.Cmd {
	m.Update(ctrlB)
	return m.Update(press('w', 0, "w"))
}

// TestAgentsBoardOpens: Ctrl+b w shows this session's agents over the
// window, and Esc closes the board.
func TestAgentsBoardOpens(t *testing.T) {
	m, r := pickerScreen(t, 80, 24)
	m.now = fixedClock
	m.Update(boardAgents(api.AgentIdle))
	openBoard(m)
	view := plain(m)
	if !strings.Contains(view, "Agents in api") || !strings.Contains(view, "2 review") || strings.Contains(view, "elsewhere") {
		t.Fatalf("board:\n%s", view)
	}
	m.Update(press(tea.KeyEscape, 0, ""))
	if strings.Contains(plain(m), "Agents in api") || len(r.sent) != 0 {
		t.Fatalf("Esc left the board open or sent %v", r.sent)
	}
}

// TestAgentsBoardJumpFocusesPane: Enter on a row asks the server to focus
// that agent's pane, which also shows its window.
func TestAgentsBoardJumpFocusesPane(t *testing.T) {
	m, r := pickerScreen(t, 80, 24)
	m.now = fixedClock
	m.Update(boardAgents(api.AgentNeedsYou))
	openBoard(m)
	m.Update(enter)
	if len(r.sent) != 1 {
		t.Fatalf("sent %v, want one focus command", r.sent)
	}
	cmd, ok := r.sent[0].(*api.Command)
	if !ok || cmd.Op != api.OpFocus || cmd.Target != 7 || len(cmd.Args) != 0 {
		t.Fatalf("sent %#v, want focus of pane 7, the agent that needs you", r.sent[0])
	}
	if strings.Contains(plain(m), "Agents in api") {
		t.Fatal("the board stays open after Enter")
	}
}

// TestAgentsBoardFollowsTheServer: a new agent list changes the open
// board without a key press.
func TestAgentsBoardFollowsTheServer(t *testing.T) {
	m, _ := pickerScreen(t, 80, 24)
	m.now = fixedClock
	m.Update(boardAgents(api.AgentIdle))
	openBoard(m)
	if strings.Contains(plain(m), "needs you") {
		t.Fatalf("board before the change:\n%s", plain(m))
	}
	m.Update(boardAgents(api.AgentNeedsYou))
	if !strings.Contains(plain(m), "● needs you") {
		t.Fatalf("board after the change:\n%s", plain(m))
	}
}

func TestAgentsPaneEnter(t *testing.T) {
	r := &recorder{}
	m := New(r.send)
	m.now = fixedClock
	m.SetSize(100, 30)
	m.Update(&api.Layout{Session: "api", Active: 1, Windows: []api.WindowInfo{{Index: 1, Panes: []api.PaneInfo{
		{ID: 3, Kind: api.PaneAgents, Rect: api.Rect{W: 50, H: 27}, Focused: true},
	}}}})
	m.Update(boardAgents(api.AgentNeedsYou))
	p, ok := m.own[3].(*agentsPane)
	if !ok {
		t.Fatalf("pane %T, want *agentsPane", m.own[3])
	}
	msg, _ := p.Key(enter.Key())
	cmd, ok := msg.(*api.Command)
	if !ok || cmd.Op != api.OpFocus || cmd.Target != 7 {
		t.Fatalf("Enter returned %#v, want focus of pane 7", msg)
	}
}

func TestAgentsPaneStopTask(t *testing.T) {
	for _, run := range []string{"run-1", ""} {
		t.Run("run="+run, func(t *testing.T) {
			m, r := newAgentsTaskScreen(t, run)
			p := m.own[3].(*agentsPane)
			p.Key(press(tea.KeyDown, 0, "").Key()) // parent
			p.Key(press(tea.KeyDown, 0, "").Key()) // child
			msg, note := p.Key(enter.Key())
			if run == "" {
				if msg != nil || note == "" || len(r.sent) != 0 {
					t.Fatalf("empty-run stop returned %v, %q; sent %v", msg, note, r.sent)
				}
				return
			}
			action, ok := msg.(*api.SidePaneAction)
			if !ok || action.Pane != 3 || action.Action != api.AgentsActStopTask || len(action.Args) != 3 ||
				action.Args[api.AgentsArgChatPane] != "4" || action.Args[api.AgentsArgTask] != "child" || action.Args[api.AgentsArgRun] != run {
				t.Fatalf("stop action = %#v, want only child/run-1", msg)
			}
		})
	}
}

func TestAgentsPaneStopTaskMouse(t *testing.T) {
	m, _ := newAgentsTaskScreen(t, "run-1")
	p := m.own[3].(*agentsPane)
	p.Key(press(tea.KeyDown, 0, "").Key())
	p.Key(press(tea.KeyDown, 0, "").Key())
	msg, _ := p.Click(1, p.h-2)
	action, ok := msg.(*api.SidePaneAction)
	if !ok || action.Action != api.AgentsActStopTask || action.Args[api.AgentsArgTask] != "child" {
		t.Fatalf("click returned %#v, want stop of the selected child", msg)
	}
}

func TestAgentsPaneAgentMouseFocus(t *testing.T) {
	m, _ := newAgentsTaskScreen(t, "run-1")
	p := m.own[3].(*agentsPane)
	msg, note := p.Click(1, 1)
	command, ok := msg.(*api.Command)
	if !ok || note != "" || command.Op != api.OpFocus || command.Target != 4 {
		t.Fatalf("agent click returned %#v, %q; want focus of pane 4", msg, note)
	}
}

func TestAgentsPaneShortPaneDoesNotFocusInvisibleRows(t *testing.T) {
	m, _ := newAgentsTaskScreen(t, "run-1")
	p := m.own[3].(*agentsPane)
	p.SetSize(80, 2)
	msg, note := p.Click(20, 1)
	if msg != nil || note != "" {
		t.Fatalf("short-pane click returned %#v, %q; want no action", msg, note)
	}
}

func TestAgentsPaneReportsOmittedTasks(t *testing.T) {
	m, _ := newAgentsTaskScreen(t, "run-1")
	p := m.own[3].(*agentsPane)
	state := api.AgentsState{OmittedTasks: 14}
	msg, err := api.NewSidePaneState(3, p.rev+1, state)
	if err != nil {
		t.Fatal(err)
	}
	p.Feed(msg)
	view := strings.Join(p.View(), "\n")
	if !strings.Contains(view, "14 tasks omitted") {
		t.Fatalf("agents pane does not report omitted tasks:\n%s", view)
	}
}

func newAgentsTaskScreen(t *testing.T, run string) (*Model, *recorder) {
	t.Helper()
	r := &recorder{}
	m := New(r.send)
	m.now = fixedClock
	m.SetSize(100, 30)
	m.Update(&api.Layout{Session: "api", Active: 1, Windows: []api.WindowInfo{{Index: 1, Panes: []api.PaneInfo{
		{ID: 3, Kind: api.PaneAgents, Rect: api.Rect{W: 80, H: 27}, Focused: true},
	}}}})
	m.Update(&api.AgentList{Agents: []api.AgentInfo{{Session: "api", Window: 1, WindowName: "chat", Pane: 4, Kind: api.AgentKindChat, State: api.AgentWorking, Since: fixedClock()}}})
	state := api.AgentsState{Tasks: []api.AgentTasks{{Pane: 4, Tasks: []api.RuntimeTask{
		{ID: "parent", Run: "run-1", Description: "Parent", State: "running"},
		{ID: "child", Run: run, Parent: "parent", Depth: 1, Description: "Child", State: "running"},
	}}}}
	msg, err := api.NewSidePaneState(3, 1, state)
	if err != nil {
		t.Fatal(err)
	}
	m.Update(msg)
	return m, r
}
