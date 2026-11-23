package agents

import (
	"cmp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/picker"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

type paneRow struct {
	pane int
	task *api.RuntimeTask
}

// taskKey handles navigation over agents and their runtime tasks.
func (b *Board) taskKey(k tea.Key) picker.Result {
	_, rows := b.paneRows(theme.Default().Glyphs)
	if len(rows) == 0 {
		return b.keyAgent(k)
	}
	i := b.selectedRow(rows)
	switch {
	case k.Code == tea.KeyEscape || k.Text == "q":
		return picker.Cancelled
	case k.Code == tea.KeyEnter:
		return picker.Accepted
	case k.Code == tea.KeyUp || k.Text == "k":
		i = picker.Move(i, -1, len(rows))
	case k.Code == tea.KeyDown || k.Text == "j":
		i = picker.Move(i, 1, len(rows))
	case k.Code == tea.KeyPgUp:
		i = max(i-page, 0)
	case k.Code == tea.KeyPgDown:
		i = min(i+page, len(rows)-1)
	case k.Code == tea.KeyHome:
		i = 0
	case k.Code == tea.KeyEnd:
		i = len(rows) - 1
	default:
		return picker.Open
	}
	b.selectRow(rows[i])
	return picker.Open
}

func (b *Board) selectedRow(rows []paneRow) int {
	for i, row := range rows {
		if b.taskID != "" && row.task != nil && row.pane == b.taskPane && row.task.ID == b.taskID {
			return i
		}
		if b.taskID == "" && row.task == nil && row.pane == b.pane {
			return i
		}
	}
	return 0
}

func (b *Board) selectRow(row paneRow) {
	b.pane = row.pane
	if row.task == nil {
		b.taskPane, b.taskID = 0, ""
		return
	}
	b.taskPane, b.taskID = row.pane, row.task.ID
}

func (b *Board) paneRows(g theme.Glyphs) ([]ui.ListItem, []paneRow) {
	items, rows := make([]ui.ListItem, 0, len(b.agents)), make([]paneRow, 0, len(b.agents))
	byPane := make(map[int]ui.ListItem, len(b.agents))
	agentItems := b.items(g)
	for i, agent := range b.agents {
		byPane[agent.Pane] = agentItems[i]
	}
	for _, agent := range b.agents {
		items = append(items, byPane[agent.Pane])
		rows = append(rows, paneRow{pane: agent.Pane})
		if agent.Kind != api.AgentKindChat {
			continue
		}
		tasks := b.orderedTasks(agent.Pane)
		for _, task := range tasks {
			branch := treeBranch(g, task.last)
			desc := ui.PlainLine(task.task.Description)
			prefix := strings.Repeat("  ", task.depth) + branch + " "
			state := task.task.State
			if task.task.Run == "" && !terminalState(state) {
				state = "stop unavailable: no run identity"
			}
			item := ui.ListItem{Cols: []string{prefix + desc, ui.PlainLine(state)}}
			items = append(items, item)
			copyTask := task.task
			rows = append(rows, paneRow{pane: agent.Pane, task: &copyTask})
		}
	}
	return items, rows
}

type treeTask struct {
	task  api.RuntimeTask
	depth int
	last  bool
}

func (b *Board) orderedTasks(pane int) []treeTask {
	var tasks []api.RuntimeTask
	for _, group := range b.tasks {
		if group.Pane == pane {
			tasks = append(tasks, group.Tasks...)
			break
		}
	}
	slices.SortFunc(tasks, func(a, c api.RuntimeTask) int { return cmp.Compare(a.ID, c.ID) })
	known := make(map[string]bool, len(tasks))
	for _, task := range tasks {
		known[task.ID] = true
	}
	children := make(map[string][]api.RuntimeTask)
	var roots []api.RuntimeTask
	for _, task := range tasks {
		if task.Parent == "" || !known[task.Parent] || task.Parent == task.ID {
			roots = append(roots, task)
		} else {
			children[task.Parent] = append(children[task.Parent], task)
		}
	}
	var out []treeTask
	visited := make(map[string]bool, len(tasks))
	var walk func(api.RuntimeTask, int, bool)
	walk = func(task api.RuntimeTask, depth int, last bool) {
		if visited[task.ID] {
			return
		}
		visited[task.ID] = true
		out = append(out, treeTask{task: task, depth: depth, last: last})
		for i, child := range children[task.ID] {
			walk(child, depth+1, i == len(children[task.ID])-1)
		}
	}
	for i, task := range roots {
		walk(task, 0, i == len(roots)-1)
	}
	for _, task := range tasks {
		if !visited[task.ID] { // A broken cycle is shown at depth zero, never guessed.
			walk(task, 0, true)
		}
	}
	return out
}

func treeBranch(g theme.Glyphs, last bool) string {
	if g.AgentIdle == "-" || ansi.StringWidth("├") != 1 || ansi.StringWidth("└") != 1 {
		if last {
			return "\\-"
		}
		return "|-"
	}
	if last {
		return "└"
	}
	return "├"
}

func terminalState(state string) bool {
	switch state {
	case "completed", "failed", "killed", "stopped":
		return true
	default:
		return false
	}
}

func taskCanStop(task api.RuntimeTask) bool {
	return task.Run != "" && task.State != "stopping" && !terminalState(task.State)
}
