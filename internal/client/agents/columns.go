package agents

import (
	"path"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

// The item shapers below turn the board's rows into the cells a pane shows
// at its width. The fit keeps aligned columns from pushing the state, the
// tool name, or a priced estimate out of the row.

// tinyItems keeps each row's state visible when there is no room for columns.
func (b *Board) tinyItems(items []ui.ListItem, choices []paneRow, g theme.Glyphs) []ui.ListItem {
	out := make([]ui.ListItem, len(items))
	for i, choice := range choices {
		state := ""
		if choice.task != nil {
			state = choice.task.State
			if choice.task.Run == "" && !api.TerminalTaskState(state) {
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
				// From 40 cells, the tool name is part of the state, so other
				// columns shrink before it does. Narrower panes cut it first,
				// which keeps the state and the estimate.
				if doing := strings.Index(value, ": "); doing >= 0 && width < 40 {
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
			if col == stateCol {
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

// narrowItems keeps state and cost visible in a narrow pane.
func (b *Board) narrowItems(items []ui.ListItem, choices []paneRow) []ui.ListItem {
	out := make([]ui.ListItem, len(items))
	for i, choice := range choices {
		if choice.task != nil {
			state := choice.task.State
			if choice.task.Run == "" && !api.TerminalTaskState(state) {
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
			if choice.task.Run == "" && !api.TerminalTaskState(choice.task.State) && len(out[i].Cols) > 1 {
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
