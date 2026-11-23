package agents

import (
	"path"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

// Lines draws the agents board inside a pane. It uses the same item rows as
// the popup, while panes under 40 cells wide omit time and folder columns.
func (b *Board) Lines(th theme.Theme, width, height int) []string {
	if width <= 0 || height <= 0 {
		return nil
	}
	th = th.Resolve()
	lines := []string{ansi.Truncate(b.summary(), width, "")}
	if height == 1 {
		return lines
	}
	items, choices := b.paneRows(th.Glyphs)
	selected := b.selectedRow(choices)
	_, selectedTask, hasTask := b.TaskChoice()
	showStop := hasTask && taskCanStop(selectedTask)
	footer := 1
	if showStop {
		footer++
	}
	if height > 2 {
		if len(b.agents) == 0 {
			lines = append(lines, ansi.Truncate("No agents in this session.", width, ""))
		} else {
			if width < 40 {
				items = b.narrowItems(items, choices)
			} else if len(b.tasks) > 0 && width < 100 {
				items = b.compactItems(items, choices)
			}
			list, _ := ui.ListRows(th, ui.ListOptions{Items: items, Selected: selected, Width: width, Height: max(height-1-footer, 0)})
			if list != "" {
				lines = append(lines, strings.Split(list, "\n")...)
			}
		}
	}
	for len(lines) < height-footer {
		lines = append(lines, "")
	}
	if len(lines) > height-footer {
		lines = lines[:height-footer]
	}
	if showStop {
		lines = append(lines, lipgloss.NewStyle().Foreground(th.Accent).Render("[ Stop task ]"))
	}
	enterHint := "focus"
	if hasTask {
		enterHint = "stop task"
	}
	lines = append(lines, ui.KeyHints(th, []ui.Hint{{Key: "enter", Desc: enterHint}, {Key: "↑↓", Desc: "select"}}, width))
	return lines
}

// ClickPane selects a row in the pane or activates its Stop task button.
func (b *Board) ClickPane(x, y, width, height int, th theme.Theme) bool {
	_, task, hasTask := b.TaskChoice()
	if hasTask && taskCanStop(task) && y == height-2 && x >= 0 && x < len("[ Stop task ]") {
		return true
	}
	if y < 1 || width <= 0 || height <= 1 {
		return false
	}
	items, rows := b.paneRows(th.Resolve().Glyphs)
	var selected api.RuntimeTask
	_, selected, hasTask = b.TaskChoice()
	footer := 1
	if hasTask && taskCanStop(selected) {
		footer++
	}
	_, visible := ui.ListRows(th.Resolve(), ui.ListOptions{Items: items, Selected: b.selectedRow(rows), Width: width, Height: max(height-1-footer, 0)})
	index := y - 1
	if index < 0 || index >= len(visible) {
		return false
	}
	b.selectRow(rows[visible[index]])
	return false
}

// narrowItems keeps state and cost visible in a narrow pane.
func (b *Board) narrowItems(items []ui.ListItem, choices []paneRow) []ui.ListItem {
	out := make([]ui.ListItem, len(items))
	for i, choice := range choices {
		if choice.task != nil {
			state := choice.task.State
			if choice.task.Run == "" && !terminalState(state) {
				state = "no run identity"
			}
			desc := ansi.Truncate(items[i].Cols[0], 20, "…")
			out[i] = ui.ListItem{Cols: []string{desc, state}}
			continue
		}
		a, ok := b.agent(choice.pane)
		if !ok || len(items[i].Cols) < 3 {
			continue
		}
		cols := []string{strconv.Itoa(a.Window), items[i].Cols[2]}
		if a.Kind == api.AgentKindChat {
			cost := a.Model
			if b.usage && a.Cost > 0 {
				cost = ui.Dollars(a.Cost) + " est."
			}
			cols = append(cols, cost)
		}
		out[i] = ui.ListItem{Cols: cols}
	}
	return out
}

// compactItems keeps the important cells visible in a medium width pane.
func (b *Board) compactItems(items []ui.ListItem, choices []paneRow) []ui.ListItem {
	out := make([]ui.ListItem, len(items))
	for i, choice := range choices {
		if choice.task != nil {
			out[i] = items[i]
			continue
		}
		a, ok := b.agent(choice.pane)
		if !ok || len(items[i].Cols) < 3 {
			continue
		}
		cols := append([]string(nil), items[i].Cols[:3]...)
		if a.Kind == api.AgentKindChat {
			model := path.Base(a.Model)
			if b.usage && a.Cost > 0 {
				model += "  " + ui.Dollars(a.Cost) + " est."
			}
			cols = append(cols, model)
		}
		out[i] = ui.ListItem{Cols: cols}
	}
	return out
}

func (b *Board) agent(pane int) (api.AgentInfo, bool) {
	for _, agent := range b.agents {
		if agent.Pane == pane {
			return agent, true
		}
	}
	return api.AgentInfo{}, false
}
