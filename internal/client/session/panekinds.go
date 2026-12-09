package session

import "github.com/emmyfong/snow/pkg/api"

// ownKinds makes the pane the client draws for each pane kind it knows.
// The server draws a terminal itself. Any other kind not listed here gets
// an unknownPane, so a newer server's pane never breaks this client.
var ownKinds = map[string]func(m *Model, id int) ownPane{
	api.PaneChat:    func(m *Model, id int) ownPane { return newChatPane(id, m.theme, m.now, !m.hideUsage) },
	api.PaneGit:     func(m *Model, id int) ownPane { return newGitPane(id, m.theme) },
	api.PaneFiles:   func(m *Model, id int) ownPane { return newFilesPane(id, m.theme) },
	api.PaneSidebar: func(m *Model, id int) ownPane { return newSidebarPane(id, m.theme) },
	api.PaneViewer:  func(m *Model, id int) ownPane { return newViewerPane(id, m.theme) },
	api.PaneUsage:   func(m *Model, id int) ownPane { return newUsagePane(id, m.theme) },
	api.PaneSkills:  func(m *Model, id int) ownPane { return newSkillsPane(id, m.theme) },
	api.PaneContext: func(m *Model, id int) ownPane { return newContextPane(id, m.theme) },
	api.PaneAgents: func(m *Model, id int) ownPane {
		return newAgentsPane(id, m.agentsSession(), m.theme, !m.hideUsage, m.now)
	},
}

func (m *Model) agentsSession() string {
	if m.layout == nil {
		return ""
	}
	return m.layout.Session
}

// newOwnPane returns the pane for kind, or nil for a terminal pane.
func (m *Model) newOwnPane(kind string, id int) ownPane {
	if kind == api.PaneTerminal || kind == "" {
		return nil
	}
	if mk, ok := ownKinds[kind]; ok {
		p := mk(m, id)
		m.giveAgents(p)
		return p
	}
	return newUnknownPane(kind, m.theme)
}
