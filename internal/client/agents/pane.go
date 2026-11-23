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
	if height > 2 {
		if len(b.agents) == 0 {
			lines = append(lines, ansi.Truncate("No agents in this session.", width, ""))
		} else {
			items := b.items(th.Glyphs)
			if width < 40 {
				items = b.narrowItems(items)
			} else if width < 100 {
				items = b.compactItems(items)
			}
			list, _ := ui.ListRows(th, ui.ListOptions{Items: items, Selected: b.index(), Width: width, Height: height - 2})
			if list != "" {
				lines = append(lines, strings.Split(list, "\n")...)
			}
		}
	}
	for len(lines) < height-1 {
		lines = append(lines, "")
	}
	if len(lines) > height-1 {
		lines = lines[:height-1]
	}
	lines = append(lines, ui.KeyHints(th, []ui.Hint{{Key: "enter", Desc: "focus"}, {Key: "↑↓", Desc: "select"}}, width))
	return lines
}

// narrowItems keeps the state, role, branch, and cost cells without making
// a long model name hide the chat's cost in a narrow pane.
func (b *Board) narrowItems(items []ui.ListItem) []ui.ListItem {
	out := make([]ui.ListItem, len(items))
	for i, a := range b.agents {
		if len(items[i].Cols) < 3 {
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
func (b *Board) compactItems(items []ui.ListItem) []ui.ListItem {
	out := make([]ui.ListItem, len(items))
	for i, a := range b.agents {
		if len(items[i].Cols) < 3 {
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
