package session

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/command"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/themepick"
	"github.com/emmyfong/snow/pkg/api"
)

// commandRuns maps each session command in internal/client/command to what
// it does on this screen. Rest is what was typed after the command's name.
var commandRuns = map[string]func(m *Model, rest string) tea.Cmd{
	"new":      (*Model).cmdNew,
	"switch":   (*Model).cmdSwitch,
	"rename":   (*Model).cmdRename,
	"kill":     (*Model).cmdKill,
	"theme":    (*Model).cmdTheme,
	"settings": (*Model).cmdSettings,
	"chat":     (*Model).cmdChat,
	"agents":   (*Model).cmdAgents,
	"open":     (*Model).cmdOpen,
	"layout":   (*Model).cmdLayout,
	"help":     (*Model).cmdHelp,
	"menu":     (*Model).cmdMenu,
}

func (m *Model) cmdSettings(string) tea.Cmd {
	return func() tea.Msg { return command.SettingsMsg{} }
}

// cmdLayout arranges the focused pane's window as a preset; with no name
// it shows the preset picker.
func (m *Model) cmdLayout(name string) tea.Cmd {
	m.closePrompt(false)
	p := m.focused()
	if p == nil {
		return nil
	}
	if name == "" {
		return m.openLayoutPicker(p.ID)
	}
	m.arrange(p.ID, name)
	return nil
}

// cmdOpen opens a pane of kind beside the focused pane, or focuses the one
// its window has; with no kind it shows the kind picker.
func (m *Model) cmdOpen(kind string) tea.Cmd {
	m.closePrompt(false)
	p := m.focused()
	if p == nil {
		return nil
	}
	if kind == "" {
		return m.openKindPicker(p.ID)
	}
	m.openKind(p.ID, kind)
	return nil
}

// cmdChat opens a chat beside the focused pane.
func (m *Model) cmdChat(string) tea.Cmd {
	m.closePrompt(false)
	m.newChat()
	return nil
}

// current is the name of the session on screen, or "" before the first
// Layout.
func (m *Model) current() string {
	if m.layout == nil {
		return ""
	}
	return m.layout.Session
}

func (m *Model) exists(name string) bool {
	return slices.ContainsFunc(m.sessions, func(s api.SessionInfo) bool { return s.Name == name })
}

// cmdNew opens the named session, creating it when it does not exist, or
// starts a numbered one. This session keeps running.
func (m *Model) cmdNew(name string) tea.Cmd {
	if name != "" {
		if !m.exists(name) {
			if err := api.ValidNewSessionName(name); err != nil {
				m.prompt.notice = "new: " + command.Reason(err)
				return nil
			}
		}
	}
	m.closePrompt(false)
	if name != "" && name == m.current() {
		return nil
	}
	return switchTo(SwitchMsg{Session: name, Create: name == "" || !m.exists(name)})
}

// cmdSwitch switches to the named session, or opens the session list.
func (m *Model) cmdSwitch(name string) tea.Cmd {
	switch {
	case name == "":
		m.closePrompt(false)
		return m.openSessions()
	case !m.exists(name):
		m.prompt.notice = "No session named " + name + "."
		return nil
	}
	m.closePrompt(false)
	if name == m.current() {
		return nil
	}
	return switchTo(SwitchMsg{Session: name})
}

// cmdRename renames this session to name, or asks for the new name.
func (m *Model) cmdRename(name string) tea.Cmd {
	if name == "" {
		m.closePrompt(false)
		m.prompt = &prompting{mode: modeName, input: m.current()}
		return nil
	}
	return m.renameTo(name)
}

// renameTo renames this session, unless the server would refuse the name.
func (m *Model) renameTo(name string) tea.Cmd {
	if err := api.ValidNewSessionName(name); err != nil {
		m.prompt.notice = "rename: " + command.Reason(err)
		return nil
	}
	m.closePrompt(false)
	if cur := m.current(); cur != "" && name != cur {
		m.send(&api.RenameSession{Session: cur, Name: name})
	}
	return nil
}

// cmdKill asks before it ends the named session, or this one.
func (m *Model) cmdKill(name string) tea.Cmd {
	if name == "" {
		name = m.current()
	}
	if name != m.current() && !m.exists(name) {
		m.prompt.notice = "No session named " + name + "."
		return nil
	}
	m.closePrompt(false)
	if name != "" {
		m.confirmKill(name)
	}
	return nil
}

// cmdTheme uses the named theme, or lists the themes to pick from.
func (m *Model) cmdTheme(name string) tea.Cmd {
	if name == "" {
		m.closePrompt(false)
		m.prompt = &prompting{mode: modeThemes}
		m.prompt.themePick = themepick.New(theme.Builtin(), m.base)
		m.prompt.sel = m.prompt.themePick.Selected()
		return nil
	}
	th, err := theme.Named(name)
	if err != nil {
		m.prompt.notice = "No theme named " + name + ". Type theme alone to list them."
		return nil
	}
	m.closePrompt(false)
	return useTheme(th.Name)
}

func useTheme(name string) tea.Cmd { return func() tea.Msg { return command.ThemeMsg{Name: name} } }

func (m *Model) cmdHelp(string) tea.Cmd {
	m.closePrompt(false)
	return m.openSessionHelp()
}

func (m *Model) cmdMenu(string) tea.Cmd {
	m.closePrompt(false)
	m.openWindowMenu()
	return nil
}
