package agents

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
)

const stopTaskLabel = "[ Stop task ]"

// paneShape is one agents pane at one size: the rows to draw, the choice
// behind each row, the selected row, and the footer lines below the list.
type paneShape struct {
	items    []ui.ListItem
	choices  []paneRow
	selected int
	showStop bool
	footer   int
}

// shape fits the board's rows to a pane of width by height.
func (b *Board) shape(th theme.Theme, width, height int) paneShape {
	items, choices := b.paneRows(th.Glyphs)
	_, task, hasTask := b.TaskChoice()
	showStop := hasTask && task.CanStop() && width >= ansi.StringWidth(stopTaskLabel) && height >= 4
	footer := 1
	if showStop {
		footer++
	}
	switch {
	case width < 20:
		items = b.tinyItems(items, choices, th.Glyphs)
	case width < 40:
		items = b.narrowItems(items, choices)
	case width < 60 || len(b.tasks) > 0 && width < 100:
		items = b.compactItems(items, choices)
	}
	if width >= 20 && width < 100 {
		stateCol := 2
		if width < 40 {
			stateCol = 1
		}
		items = fitAgentStates(th, items, choices, width, stateCol)
	}
	return paneShape{items: items, choices: choices, selected: b.selectedRow(choices), showStop: showStop, footer: footer}
}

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
	sh := b.shape(th, width, height)
	if height > 2 {
		if len(b.agents) == 0 {
			lines = append(lines, ansi.Truncate("No agents in this session.", width, ""))
		} else {
			list, _ := paneListRows(th, sh.items, sh.choices, sh.selected, width, max(height-1-sh.footer, 0))
			if list != "" {
				lines = append(lines, strings.Split(list, "\n")...)
			}
		}
	}
	for len(lines) < height-sh.footer {
		lines = append(lines, "")
	}
	if len(lines) > height-sh.footer {
		lines = lines[:height-sh.footer]
	}
	if sh.showStop {
		lines = append(lines, lipgloss.NewStyle().Foreground(th.Accent).Render(stopTaskLabel))
	}
	enterHint := "focus"
	if _, _, hasTask := b.TaskChoice(); hasTask {
		enterHint = "stop task"
	}
	lines = append(lines, ui.KeyHints(th, []ui.Hint{{Key: "enter", Desc: enterHint}, {Key: "↑↓", Desc: "select"}}, width))
	return lines
}

// ClickPane focuses an agent row, selects a task row, or activates Stop task.
func (b *Board) ClickPane(x, y, width, height int, th theme.Theme) (focusPane int, stopTask bool) {
	th = th.Resolve()
	_, task, hasTask := b.TaskChoice()
	buttonVisible := hasTask && task.CanStop() && width >= ansi.StringWidth(stopTaskLabel) && height >= 4
	if buttonVisible && y == height-2 && x >= 0 && x < ansi.StringWidth(stopTaskLabel) {
		return 0, true
	}
	if y < 1 || width <= 0 || height < 3 {
		return 0, false
	}
	sh := b.shape(th, width, height)
	listHeight := max(height-1-sh.footer, 0)
	if listHeight == 0 {
		return 0, false
	}
	_, visible := paneListRows(th, sh.items, sh.choices, sh.selected, width, listHeight)
	index := y - 1
	if index < 0 || index >= len(visible) {
		return 0, false
	}
	row := sh.choices[visible[index]]
	b.selectRow(row)
	if row.task == nil {
		return row.pane, false
	}
	return 0, false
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
