package home

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/command"
	"github.com/emmyfong/snow/internal/client/sessionlist"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

// View draws the home page.
func (m *Model) View() tea.View {
	th := m.theme
	p := m.layout()
	muted := lipgloss.NewStyle().Foreground(th.Muted)
	lines := make([]string, 0, m.rows)
	for range p.top {
		lines = append(lines, "")
	}
	if p.header {
		lines = append(lines, strings.Split(ui.Wordmark(th, m.cols), "\n")...)
		lines = append(lines, center(muted.Render(m.version), m.cols), "")
	}
	in := ui.InputOptions{
		Value: m.input, Placeholder: "session name, Enter for a new one, / for commands",
		Prompt: th.Glyphs.Pointer, Width: max(p.width-2, 0), Focused: true,
	}
	if m.naming != nil {
		in.Value, in.Placeholder, in.Prompt = m.naming.name, "", m.namingPrompt()
	}
	field := ui.Input(th, in)
	lines = append(lines, indent(strings.Split(ui.Panel(th, ui.PanelOptions{Body: field, Width: p.width}), "\n"), p.x)...)
	notice := ""
	switch {
	case m.notice != "":
		notice = indent([]string{lipgloss.NewStyle().Foreground(th.Error).Render(ansi.Truncate(m.notice, p.width, "…"))}, p.x)[0]
	case m.tip != "":
		notice = indent([]string{muted.Render(ansi.Truncate(m.tip, p.width, "…"))}, p.x)[0]
	case m.updateVersion != "":
		hint := "Run snow update for " + m.updateVersion
		notice = indent([]string{muted.Render(ansi.Truncate(hint, p.width, "…"))}, p.x)[0]
	}
	lines = append(lines, notice)
	switch {
	case m.themePick != nil:
		lines = append(lines, m.themeList(p)...)
	case m.commanding():
		lines = append(lines, m.commandList(p)...)
		if b := p.sessions; b.lines > 0 {
			lines = append(lines, "")
			lines = append(lines, m.sessionList(p.x, p.width, b, m.sessions, m.targetIndex())...)
		}
	case m.showStarters():
		lines = append(lines, m.starterList(p)...)
		if p.list.lines > 0 {
			lines = append(lines, "")
			lines = append(lines, m.sessionList(p.x, p.width, p.list, m.shown(), m.listSel())...)
		}
		lines = append(lines, indent(m.noteLines(), p.x)...)
	default:
		lines = append(lines, m.sessionList(p.x, p.width, p.list, m.shown(), m.listSel())...)
		lines = append(lines, indent(m.noteLines(), p.x)...)
	}
	lines = append(lines, "", indent([]string{ui.KeyHints(th, m.hints(), p.width)}, p.x)[0])
	for len(lines) < m.rows {
		lines = append(lines, "")
	}
	for i, l := range lines[:m.rows] {
		lines[i] = ansi.Truncate(l, m.cols, "") + strings.Repeat(" ", max(m.cols-ansi.StringWidth(l), 0))
	}
	content := strings.Join(lines[:m.rows], "\n")
	switch {
	case m.confirm != nil:
		box, x, y := m.confirm.View(th, m.cols, m.rows)
		content = ui.Overlay(content, box, x, y)
	case m.help:
		box, x, y := m.helpPanel()
		content = ui.Overlay(content, box, x, y)
	}
	if m.dialog != nil {
		box, x, y := m.dialog.View(th, m.cols, m.rows)
		content = ui.Overlay(content, box, x, y)
	}
	v := tea.NewView(content)
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

// sessionList draws the label and the sessions b shows, from x, width
// wide, with sessions[selected] highlighted.
func (m *Model) sessionList(x, width int, b band, sessions []api.SessionInfo, selected int) []string {
	var items []ui.ListItem
	if b.count > 0 {
		items = sessionlist.Items(sessions[b.first:b.first+b.count], m.now(), m.theme.Glyphs)
	}
	empty := "No sessions yet. Type a name and press Enter."
	if !m.commanding() && len(m.sessions) > 0 && len(sessions) == 0 {
		name := strings.TrimSpace(m.input)
		empty = ansi.Truncate(`No session matches "`+name+`". Press Enter to create it.`, width, "…")
	}
	lines := m.titledList("Sessions", x, width, items, selected-b.first, empty)
	if !m.commanding() && len(sessions) > b.count && b.count < b.lines {
		more := len(sessions) - b.count
		lines = append(lines, indent([]string{lipgloss.NewStyle().Foreground(m.theme.Muted).Render("... " + strconv.Itoa(more) + " more")}, x)...)
	}
	return lines
}

// commandList draws the label and the matching commands that fit.
func (m *Model) commandList(p placement) []string {
	// With no match the band scrolls past the end; slice only what shows.
	var items []ui.ListItem
	if p.list.count > 0 {
		items = command.NewList(m.matches()[p.list.first:p.list.first+p.list.count], false, true).Items
	}
	return m.titledList("Commands", p.x, p.width, items, m.cmdSel-p.list.first, "No command matches. Type /help to see them all.")
}

// titledList draws a muted label and, under it, items as a list from x,
// width wide, with items[selected] highlighted. With no items and empty
// set, it draws empty, muted, in place of the list.
func (m *Model) titledList(label string, x, width int, items []ui.ListItem, selected int, empty string) []string {
	muted := lipgloss.NewStyle().Foreground(m.theme.Muted)
	lines := indent([]string{muted.Render(label)}, x)
	if len(items) == 0 && empty != "" {
		return append(lines, indent([]string{muted.Render(empty)}, x)...)
	}
	list := ui.List(m.theme, ui.ListOptions{Items: items, Selected: selected, Width: width})
	return append(lines, indent(strings.Split(list, "\n"), x)...)
}

// hints are the keys the page answers to now.
func (m *Model) hints() []ui.Hint {
	if m.themePick != nil {
		return []ui.Hint{{Key: "enter", Desc: "keep"}, {Key: "↑↓", Desc: "preview"}, {Key: "esc", Desc: "cancel"}}
	}
	if m.naming != nil {
		return []ui.Hint{{Key: "enter", Desc: "rename"}, {Key: "ctrl+u", Desc: "clear"}, {Key: "esc", Desc: "back"}}
	}
	if m.pickingSession() {
		return []ui.Hint{{Key: "enter", Desc: "run"}, {Key: "↑↓", Desc: "pick session"}, {Key: "esc", Desc: "clear"}}
	}
	if m.commanding() {
		return []ui.Hint{{Key: "enter", Desc: "run"}, {Key: "tab", Desc: "complete"}, {Key: "↑↓", Desc: "select"}, {Key: "esc", Desc: "clear"}}
	}
	if m.start >= 0 && m.showStarters() {
		return []ui.Hint{{Key: "enter", Desc: "run"}, {Key: "↑↓", Desc: "select"}, {Key: "esc", Desc: "clear"}}
	}
	choice := m.choice()
	enter := "new session"
	if choice.Session != "" {
		name := ansi.Truncate(choice.Session, 20, "…")
		if choice.Create {
			enter = "create " + name + " in Chat"
		} else {
			enter = "open " + name
		}
	}
	return []ui.Hint{{Key: "enter", Desc: enter}, {Key: "/", Desc: "commands"}, {Key: "↑↓", Desc: "select"}, {Key: "esc", Desc: "leave"}}
}

func indent(rows []string, x int) []string {
	pad := strings.Repeat(" ", x)
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = pad + r
	}
	return out
}

func center(s string, width int) string {
	return strings.Repeat(" ", max((width-ansi.StringWidth(s))/2, 0)) + s
}

// maxNotes bounds the note lines on the page; the rest are counted.
const maxNotes = 3

// noteLines are the server's hint, then its notes on saved sessions, shown
// under the sessions: files it could not read, or saving that fails. A long path keeps its end, where the file name
// is.
func (m *Model) noteLines() []string {
	if m.themePick != nil || m.commanding() || (len(m.notes) == 0 && m.hint == "") {
		return nil
	}
	style := lipgloss.NewStyle().Foreground(m.theme.Error)
	width := min(64, max(m.cols-4, 0))
	var out []string
	if m.hint != "" {
		// A tip, not a problem: muted, and cut at its end.
		out = append(out, lipgloss.NewStyle().Foreground(m.theme.Muted).Render(ansi.Truncate(m.hint, width, "…")))
	}
	for i, note := range m.notes {
		if i == maxNotes-1 && len(m.notes) > maxNotes {
			note = strconv.Itoa(len(m.notes)-i) + " more notes about saved sessions; see the log"
		} else if i >= maxNotes {
			break
		}
		if ansi.StringWidth(note) > width {
			note = "…" + ansi.TruncateLeft(note, ansi.StringWidth(note)-width+1, "")
		}
		out = append(out, style.Render(note))
		if i+1 == maxNotes {
			break
		}
	}
	return out
}
