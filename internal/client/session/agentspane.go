package session

import (
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/agents"
	"github.com/emmyfong/snow/internal/client/picker"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

// agentsPane adapts the agents board to an own pane.
type agentsPane struct {
	board   *agents.Board
	th      theme.Theme
	id      int
	rev     uint64
	w, h    int
	tasks   []api.AgentTasks
	omitted int
}

func newAgentsPane(id int, session string, th theme.Theme, usage bool, now func() time.Time) *agentsPane {
	return &agentsPane{id: id, board: agents.NewBoard(session, usage, now), th: th}
}

func (p *agentsPane) SetSize(width, height int) { p.w, p.h = width, height }
func (p *agentsPane) SetTheme(th theme.Theme)   { p.th = th }
func (p *agentsPane) View() []string            { return p.board.Lines(p.th, p.w, p.h) }
func (*agentsPane) Cursor() (int, int, bool)    { return 0, 0, false }

// Feed validates the empty side-pane state; agent rows arrive separately.
func (p *agentsPane) Feed(msg api.Message) {
	s, ok := msg.(*api.SidePaneState)
	if !ok || s.Rev < p.rev {
		return
	}
	p.rev = s.Rev
	var state api.AgentsState
	if err := api.DecodeSideState(s, &state); err != nil {
		return
	}
	p.tasks = state.Tasks
	p.omitted = state.OmittedTasks
	p.board.SetTasks(p.tasks, p.omitted)
}

func (p *agentsPane) Key(k tea.Key) (api.Message, string) {
	if p.board.Key(k) == picker.Accepted {
		if chat, task, ok := p.board.TaskChoice(); ok {
			return p.stopTask(chat, task)
		}
		if pane, ok := p.board.Choice(); ok {
			return &api.Command{Op: api.OpFocus, Target: pane}, ""
		}
	}
	return nil, ""
}

func (p *agentsPane) Click(x, y int) (api.Message, string) {
	focus, stop := p.board.ClickPane(x, y, p.w, p.h, p.th)
	if stop {
		if chat, task, ok := p.board.TaskChoice(); ok {
			return p.stopTask(chat, task)
		}
	}
	if focus > 0 {
		return &api.Command{Op: api.OpFocus, Target: focus}, ""
	}
	return nil, ""
}
func (*agentsPane) Paste(string)    {}
func (*agentsPane) Scroll(int)      {}
func (*agentsPane) Animating() bool { return false }
func (*agentsPane) Tick()           {}

func (p *agentsPane) SetAgents(list []api.AgentInfo) {
	p.board.SetAgents(list)
	p.board.SetTasks(p.tasks, p.omitted)
}
func (p *agentsPane) SetTasks(list []api.AgentTasks, omitted int) {
	p.tasks = list
	p.omitted = omitted
	p.board.SetTasks(list, omitted)
}

func (p *agentsPane) stopTask(chat int, task api.RuntimeTask) (api.Message, string) {
	switch {
	case task.Run == "":
		return nil, "Claude did not identify this task run. Stop is unavailable."
	case task.State == "completed" || task.State == "failed" || task.State == "killed" || task.State == "stopped" || task.State == "stopping":
		return nil, "This task cannot be stopped."
	}
	return &api.SidePaneAction{Pane: p.id, Action: api.AgentsActStopTask, Args: map[string]string{
		api.AgentsArgChatPane: strconv.Itoa(chat), api.AgentsArgTask: task.ID, api.AgentsArgRun: task.Run,
	}}, ""
}
