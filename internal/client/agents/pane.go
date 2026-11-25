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

const stopTaskLabel = "[ Stop task ]"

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
	showStop := hasTask && taskCanStop(selectedTask) && width >= ansi.StringWidth(stopTaskLabel) && height >= 4
	footer := 1
	if showStop {
		footer++
	}
	if height > 2 {
		if len(b.agents) == 0 {
			lines = append(lines, ansi.Truncate("No agents in this session.", width, ""))
		} else {
			if width < 20 {
				items = b.tinyItems(items, choices, th.Glyphs)
			} else if width < 40 {
				items = b.narrowItems(items, choices)
			} else if len(b.tasks) > 0 && width < 100 {
				items = b.compactItems(items, choices)
			}
			if width >= 20 && width < 100 && (width < 40 || len(b.tasks) > 0) {
				stateCol := 2
				if width < 40 {
					stateCol = 1
				}
				items = fitAgentStates(th, items, choices, width, stateCol)
			}
			list, _ := paneListRows(th, items, choices, selected, width, max(height-1-footer, 0))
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
		lines = append(lines, lipgloss.NewStyle().Foreground(th.Accent).Render(stopTaskLabel))
	}
	enterHint := "focus"
	if hasTask {
		enterHint = "stop task"
	}
	lines = append(lines, ui.KeyHints(th, []ui.Hint{{Key: "enter", Desc: enterHint}, {Key: "↑↓", Desc: "select"}}, width))
	return lines
}

// ClickPane focuses an agent row, selects a task row, or activates Stop task.
func (b *Board) ClickPane(x, y, width, height int, th theme.Theme) (focusPane int, stopTask bool) {
	_, task, hasTask := b.TaskChoice()
	buttonVisible := hasTask && taskCanStop(task) && width >= ansi.StringWidth(stopTaskLabel) && height >= 4
	if buttonVisible && y == height-2 && x >= 0 && x < ansi.StringWidth(stopTaskLabel) {
		return 0, true
	}
	if y < 1 || width <= 0 || height < 3 {
		return 0, false
	}
	items, rows := b.paneRows(th.Resolve().Glyphs)
	var selected api.RuntimeTask
	_, selected, hasTask = b.TaskChoice()
	footer := 1
	if hasTask && taskCanStop(selected) && width >= ansi.StringWidth(stopTaskLabel) && height >= 4 {
		footer++
	}
	if width < 20 {
		items = b.tinyItems(items, rows, th.Resolve().Glyphs)
	} else if width < 40 {
		items = b.narrowItems(items, rows)
	} else if len(b.tasks) > 0 && width < 100 {
		items = b.compactItems(items, rows)
	}
	if width >= 20 && width < 100 && (width < 40 || len(b.tasks) > 0) {
		stateCol := 2
		if width < 40 {
			stateCol = 1
		}
		items = fitAgentStates(th.Resolve(), items, rows, width, stateCol)
	}
	listHeight := max(height-1-footer, 0)
	if listHeight == 0 {
		return 0, false
	}
	_, visible := paneListRows(th.Resolve(), items, rows, b.selectedRow(rows), width, listHeight)
	index := y - 1
	if index < 0 || index >= len(visible) {
		return 0, false
	}
	row := rows[visible[index]]
	b.selectRow(row)
	if row.task == nil {
		return row.pane, false
	}
	return 0, false
}

// tinyItems keeps each row's state visible when there is no room for columns.
func (b *Board) tinyItems(items []ui.ListItem, choices []paneRow, g theme.Glyphs) []ui.ListItem {
	out := make([]ui.ListItem, len(items))
	for i, choice := range choices {
		state := ""
		if choice.task != nil {
			state = choice.task.State
			if choice.task.Run == "" && !terminalState(state) {
				state = "no run"
			}
		} else if a, ok := b.agent(choice.pane); ok {
			state = stateText(a.State, g)
		}
		out[i] = ui.ListItem{Cols: []string{state}}
	}
	return out
}

// fitAgentStates reserves the other aligned agent columns so long tool names
// cannot push chat models and costs beyond narrow or medium panes.
func fitAgentStates(th theme.Theme, items []ui.ListItem, choices []paneRow, width, stateCol int) []ui.ListItem {
	widths := make([]int, 0)
	extra := 0
	minStateWidth := 0
	for i, item := range items {
		if i >= len(choices) || choices[i].task != nil || item.Heading != "" {
			continue
		}
		for col, value := range item.Cols {
			if col >= len(widths) {
				widths = append(widths, 0)
			}
			if col != stateCol {
				widths[col] = max(widths[col], ansi.StringWidth(value))
			} else {
				if doing := strings.Index(value, ": "); doing >= 0 {
					value = value[:doing]
				}
				minStateWidth = max(minStateWidth, ansi.StringWidth(value))
			}
		}
		if item.Alert != "" {
			alert := " " + item.Alert + " "
			if ansi.StringWidth(alert)+ansi.StringWidth(th.Glyphs.Pointer)+1 <= width {
				extra = max(extra, ansi.StringWidth(alert)+1)
			}
		}
	}
	if len(widths) <= stateCol {
		return items
	}
	otherColumns := 0
	for i, width := range widths {
		if i != stateCol {
			otherColumns += width
		}
	}
	gapWidth := max(len(widths)-1, 0) * ansi.StringWidth("   ")
	available := width - ansi.StringWidth(th.Glyphs.Pointer) - otherColumns - gapWidth - extra
	if available < minStateWidth {
		deficit := minStateWidth - available
		for col := len(widths) - 1; col >= 0 && deficit > 0; col-- {
			if col == stateCol || col == 0 {
				continue
			}
			floor := 1
			for i, item := range items {
				if i >= len(choices) || choices[i].task != nil || col >= len(item.Cols) {
					continue
				}
				_, suffix, priced := estimateSuffix(item.Cols[col])
				if priced {
					floor = max(floor, ansi.StringWidth(suffix))
				}
			}
			reduce := min(deficit, max(widths[col]-floor, 0))
			widths[col] -= reduce
			deficit -= reduce
		}
		otherColumns = 0
		for col, columnWidth := range widths {
			if col != stateCol {
				otherColumns += columnWidth
			}
		}
		available = width - ansi.StringWidth(th.Glyphs.Pointer) - otherColumns - gapWidth - extra
	}
	for i, choice := range choices {
		if choice.task != nil || i >= len(items) {
			continue
		}
		for col := range items[i].Cols {
			limit := available
			if col != stateCol {
				items[i].Cols[col] = fitAgentColumn(items[i].Cols[col], widths[col])
				continue
			} else if doing := strings.Index(items[i].Cols[col], ": "); doing >= 0 && ansi.StringWidth(items[i].Cols[col][:doing]) >= limit {
				items[i].Cols[col] = items[i].Cols[col][:doing]
			}
			items[i].Cols[col] = ansi.Truncate(items[i].Cols[col], max(limit, 0), "…")
		}
	}
	return items
}

func fitAgentColumn(value string, width int) string {
	model, suffix, priced := estimateSuffix(value)
	if !priced {
		return ansi.Truncate(value, max(width, 0), "…")
	}
	suffixWidth := ansi.StringWidth(suffix)
	if width <= suffixWidth {
		return suffix
	}
	modelWidth := width - suffixWidth - ansi.StringWidth("  ")
	if modelWidth <= 0 {
		return suffix
	}
	return ansi.Truncate(model, modelWidth, "…") + "  " + suffix
}

func estimateSuffix(value string) (model, suffix string, ok bool) {
	const estimate = " est."
	if !strings.HasSuffix(value, estimate) {
		return value, "", false
	}
	endCost := len(value) - len(estimate)
	startCost := strings.LastIndex(value[:endCost], "  $")
	if startCost < 0 {
		startCost = strings.LastIndex(value[:endCost], "  <$")
		if startCost < 0 {
			return value, "", false
		}
	}
	startCost += 2
	return value[:startCost-2], value[startCost:], true
}

// paneListRows keeps agent columns aligned with other agents while task rows
// get their own bounded description and state columns.
func paneListRows(th theme.Theme, items []ui.ListItem, choices []paneRow, selected, width, height int) (string, []int) {
	if height <= 0 || len(items) == 0 {
		return "", nil
	}
	first, last := ui.ListWindow(len(items), selected, height)
	agentItems := make([]ui.ListItem, 0, len(items))
	agentIndex := make([]int, len(items))
	for i := range agentIndex {
		agentIndex[i] = -1
	}
	selectedAgent := -1
	for i, item := range items {
		if i < len(choices) && choices[i].task != nil {
			continue
		}
		agentIndex[i] = len(agentItems)
		if i == selected {
			selectedAgent = len(agentItems)
		}
		agentItems = append(agentItems, item)
	}
	agentLines := []string(nil)
	if len(agentItems) > 0 {
		list, _ := ui.ListRows(th, ui.ListOptions{Items: agentItems, Selected: selectedAgent, Width: width})
		agentLines = strings.Split(list, "\n")
	}
	lines := make([]string, 0, last-first)
	visible := make([]int, 0, last-first)
	for i := first; i < last; i++ {
		if i >= len(choices) || choices[i].task == nil {
			lines = append(lines, agentLines[agentIndex[i]])
		} else {
			item := ui.ListItem{Cols: append([]string(nil), items[i].Cols...)}
			if len(item.Cols) > 1 {
				available := width - ansi.StringWidth(th.Glyphs.Pointer) - ansi.StringWidth("   ") - ansi.StringWidth(item.Cols[1])
				item.Cols[0] = ansi.Truncate(item.Cols[0], max(available, 0), "…")
			}
			selectedTask := -1
			if i == selected {
				selectedTask = 0
			}
			line, _ := ui.ListRows(th, ui.ListOptions{Items: []ui.ListItem{item}, Selected: selectedTask, Width: width, Height: 1})
			lines = append(lines, line)
		}
		visible = append(visible, i)
	}
	return strings.Join(lines, "\n"), visible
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
			out[i] = ui.ListItem{Cols: append([]string(nil), items[i].Cols...)}
			if choice.task.Run == "" && !terminalState(choice.task.State) && len(out[i].Cols) > 1 {
				out[i].Cols[1] = "no run identity"
			}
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
