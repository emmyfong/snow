package newsession

import (
	"github.com/emmyfong/snow/internal/client/picker"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

// SetEnvironments sets the choices and the server's initial selection.
func (m *Model) SetEnvironments(options []api.Environment, selected int) {
	m.envs = append([]api.Environment(nil), options...)
	m.envSel = 0
	if selected >= 0 && selected < len(m.envs) {
		m.envSel = selected
	}
	if m.folderPending != nil {
		environment := m.environment()
		if environment.Profile != m.folderPending.Profile || environment.Distro != m.folderPendingDistro {
			m.clearFolderCompletion()
		}
	}
	m.environmentNotice = ""
	if m.focus == envField && len(m.envs) < 2 {
		m.focus = folderField
	}
}

func (m *Model) selectEnvironment(selected int) {
	if selected < 0 || selected >= len(m.envs) {
		return
	}
	current, next := m.environment(), m.envs[selected]
	if current.Profile != next.Profile || current.Distro != next.Distro {
		m.clearFolderCompletion()
	}
	m.envSel = selected
}

// SetEnvironmentNoAnswer shows that the environment list did not arrive.
// Enter remains available with an empty profile.
func (m *Model) SetEnvironmentNoAnswer() { m.environmentNotice = "Snow did not answer. Try again." }

func (m *Model) environment() api.Environment {
	if m.envSel >= 0 && m.envSel < len(m.envs) {
		return m.envs[m.envSel]
	}
	return api.Environment{}
}
func (m *Model) environmentItems() []ui.ListItem {
	items := make([]ui.ListItem, len(m.envs))
	for i, e := range m.envs {
		items[i] = ui.ListItem{Cols: []string{e.Label}}
	}
	return items
}
func (m *Model) environmentRows() int {
	if len(m.envs) > 1 {
		return len(m.envs) + 2
	}
	return 0
}
func (m *Model) startLabelRow() int  { return startLabelRow + m.environmentRows() }
func (m *Model) startChoiceRow() int { return m.startLabelRow() + 1 }
func (m *Model) moveField(delta int) {
	m.focus = field(picker.Move(int(m.focus), delta, 4))
	if m.focus == envField && len(m.envs) < 2 {
		m.focus = field(picker.Move(int(m.focus), delta, 4))
	}
}
