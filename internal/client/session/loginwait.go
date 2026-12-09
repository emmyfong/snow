package session

import (
	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/pkg/api"
)

// WaitForLogin makes the screen open the login picker when the session's
// first layout arrives. The home page's "Connect an agent" row asks for it
// on the session it creates.
func (m *Model) WaitForLogin() { m.loginWait = true }

// openWaitingLogin opens the login picker WaitForLogin asked for, once: on
// the shown window's chat pane, else on the focused pane, where the picker
// says it works only in chat panes.
func (m *Model) openWaitingLogin() tea.Cmd {
	w := m.shown()
	if !m.loginWait || w == nil {
		return nil
	}
	if w.IDEChat != 0 && m.paneByID(w.IDEChat) == nil {
		m.send(&api.Command{Op: api.OpFocus, Target: w.IDEChat})
		return nil
	}
	m.loginWait = false
	for _, p := range w.Panes {
		if p.Kind == api.PaneChat {
			return m.openLoginPicker(p.ID)
		}
	}
	id := 0
	if p := m.focused(); p != nil {
		id = p.ID
	}
	return m.openLoginPicker(id)
}
