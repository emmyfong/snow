// Package sidebar hosts the Files and Git pane models under a switch row.
package sidebar

import (
	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/files"
	"github.com/emmyfong/snow/internal/client/gitpane"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

// Model keeps both pane models while only the selected one is visible.
type Model struct {
	pane          int
	view          string
	width, height int
	th            theme.Theme
	files         *files.Model
	git           *gitpane.Model
}

// New creates a sidebar for pane.
func New(pane int, th theme.Theme) *Model {
	return &Model{pane: pane, view: api.PaneFiles, th: th.Resolve(), files: files.New(pane, th), git: gitpane.New(pane, th)}
}

// SetState applies the newest state of the visible view.
func (m *Model) SetState(st api.SidebarState) {
	m.view = st.View
	if st.Git != nil {
		m.git.SetState(*st.Git)
	}
	if st.Files != nil {
		m.files.SetState(*st.Files)
	}
}

// SetSize reserves a row above both views.
func (m *Model) SetSize(width, height int) {
	width = max(width, 0)
	m.width, m.height = width, height
	m.files.SetSize(width, max(height-1, 0))
	m.git.SetSize(width, max(height-1, 0))
}

// SetTheme updates both views and the switch row.
func (m *Model) SetTheme(th theme.Theme) {
	m.th = th.Resolve()
	m.files.SetTheme(th)
	m.git.SetTheme(th)
}

// SetFocused reports whether the sidebar has focus.
func (m *Model) SetFocused(focused bool) { m.git.SetFocused(focused) }

// SetAgents gives Git the agents that own worktrees.
func (m *Model) SetAgents(agents []api.AgentInfo) { m.git.SetAgents(agents) }

type view interface {
	View() []string
	Key(tea.Key) api.Message
	Cursor() (x, y int, ok bool)
	Paste(string)
	Scroll(int)
}

func (m *Model) active() view {
	if m.view == api.PaneGit {
		return m.git
	}
	return m.files
}

// Key switches views with 1 and 2 outside the commit editor.
func (m *Model) Key(k tea.Key) (api.Message, string) {
	editingCommit := m.view == api.PaneGit && m.git.EditingCommit()
	if k.Mod == 0 && !editingCommit {
		switch k.Code {
		case '1':
			return m.switchView(api.PaneFiles), ""
		case '2':
			return m.switchView(api.PaneGit), ""
		}
	}
	msg := m.active().Key(k)
	return msg, m.note()
}

// Cursor maps the visible view's cursor past the switch row.
func (m *Model) Cursor() (x, y int, ok bool) {
	x, y, ok = m.active().Cursor()
	if ok {
		y++
	}
	return x, y, ok
}

// Scroll moves the shown view by rows.
func (m *Model) Scroll(rows int) { m.active().Scroll(rows) }

// Paste sends text to the shown view.
func (m *Model) Paste(text string) { m.active().Paste(text) }

// MenuActions returns the Git actions while Git is visible.
func (m *Model) MenuActions() []gitpane.Action {
	if m.view == api.PaneGit {
		return m.git.MenuActions()
	}
	return nil
}

// MenuKey resolves a Git menu action while Git is visible.
func (m *Model) MenuKey(name string) (tea.Key, bool) {
	if m.view == api.PaneGit {
		return m.git.MenuKey(name)
	}
	return tea.Key{}, false
}

func (m *Model) note() string {
	if m.view == api.PaneFiles {
		return m.files.Note()
	}
	return ""
}
