package home

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

// starter is one row of the Get started list.
type starter struct {
	Label, Hint string
	run         func(m *Model) tea.Cmd
}

// starters returns the rows in order: Connect an agent, Start a session,
// Resume saved work.
func (m *Model) starters() []starter {
	return []starter{
		{Label: "Connect an agent", Hint: "Sign in, or save a provider key", run: connectAgent},
		{Label: "Start a session", Hint: "Pick a folder to work in", run: (*Model).openNewSession},
		{Label: "Resume saved work", Hint: "Open a session that Snow saved", run: (*Model).resumeSaved},
	}
}

// showStarters reports whether the page shows the Get started list: no
// session runs, and no command, theme list, or rename is open. Saved
// sessions do not count; they show below the list.
func (m *Model) showStarters() bool {
	if m.commanding() || m.themePick != nil || m.naming != nil {
		return false
	}
	return !slices.ContainsFunc(m.sessions, func(s api.SessionInfo) bool { return s.State == api.StateRunning })
}

// connectAgent opens a new numbered session whose screen then opens the
// login picker in its chat pane.
func connectAgent(*Model) tea.Cmd { return openCmd(OpenMsg{Create: true, Login: true}) }

// resumeSaved selects the first saved session, as /sessions does, so Enter
// opens it; with none, the page says so.
func (m *Model) resumeSaved() tea.Cmd {
	m.start = -1
	if len(m.sessions) == 0 {
		m.tip = "No saved sessions yet."
		return nil
	}
	return m.cmdSessions("")
}

// sessionsFit reports whether the sessions under the Get started list have
// a line on screen. A short screen can leave them none.
func (m *Model) sessionsFit() bool { return m.layout().list.count > 0 }

// dropHiddenSession clears the session highlight when the Get started list
// leaves the sessions no line, so Enter never opens a session the user
// cannot see, and reports whether it did.
func (m *Model) dropHiddenSession() bool {
	if m.selected < 0 || !m.showStarters() || m.sessionsFit() {
		return false
	}
	m.selected = -1
	return true
}

// starterKey handles k while the Get started list shows and reports whether
// it did. Down and Up walk one order: the rows, then the saved sessions
// under them, where the session keys take over.
func (m *Model) starterKey(k tea.Key) (tea.Cmd, bool) {
	if !m.showStarters() {
		return nil, false
	}
	rows := m.starters()
	switch k.Code {
	case tea.KeyDown:
		switch {
		case m.selected >= 0:
			return nil, false
		case m.start < len(rows)-1:
			m.start++
		case m.sessionsFit():
			m.start, m.selected = -1, 0
		}
		return nil, true
	case tea.KeyUp:
		switch {
		case m.selected == 0:
			m.start, m.selected = len(rows)-1, -1
		case m.selected < 0 && m.start >= 0:
			m.start--
		default:
			return nil, false
		}
		return nil, true
	case tea.KeyEnter:
		if m.start >= 0 {
			return rows[m.start].run(m), true
		}
	case tea.KeyEscape:
		if m.start >= 0 {
			m.start = -1
			return nil, true
		}
	}
	return nil, false
}

// starterClick runs the Get started row on screen row y, if one is there,
// and reports whether it did.
func (m *Model) starterClick(p placement, y int) (tea.Cmd, bool) {
	i, ok := p.starters.rowAt(y)
	if !ok || !m.showStarters() {
		return nil, false
	}
	m.start, m.selected = i, -1
	return m.starters()[i].run(m), true
}

// starterList draws the Get started label and the rows p places.
func (m *Model) starterList(p placement) []string {
	th := m.theme
	lines := []string{indent([]string{lipgloss.NewStyle().Foreground(th.Muted).Render("Get started")}, p.x)[0]}
	b := p.starters
	rows := m.starters()[b.first : b.first+b.count]
	items := make([]ui.ListItem, len(rows))
	for i, s := range rows {
		items[i] = ui.ListItem{Cols: []string{s.Label, s.Hint}}
	}
	list := ui.List(th, ui.ListOptions{Items: items, Selected: m.start - b.first, Width: p.width})
	return append(lines, indent(strings.Split(list, "\n"), p.x)...)
}
