package session

import (
	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/mouse"
	"github.com/emmyfong/snow/pkg/api"
)

// mouseWheel sends a wheel step to the pane under the pointer when its
// program asked for the mouse.
func (m *Model) mouseWheel(ev tea.Mouse) tea.Cmd {
	h := m.hit(ev.X, ev.Y)
	if h.Kind != mouse.Pane {
		return nil
	}
	st := m.panes[h.Pane]
	b := apiButton(ev.Button)
	if st == nil || (b != api.ButtonWheelUp && b != api.ButtonWheelDown) {
		return nil
	}
	if c := m.own[h.Pane]; c != nil {
		if b == api.ButtonWheelUp {
			c.Scroll(wheelRows)
		} else {
			c.Scroll(-wheelRows)
		}
		return nil
	}
	if st.mouse {
		m.send(&api.Mouse{Pane: h.Pane, X: h.X, Y: h.Y, Button: b, Action: api.ActionPress})
		return nil
	}
	// A pane that did not ask for the mouse scrolls its history, as in tmux:
	// the wheel focuses it and opens copy mode over it, so keys go where
	// the user is looking. Copy mode keeps the notch until its history
	// arrives.
	if p := m.paneByID(h.Pane); p != nil && !p.Focused {
		m.send(&api.Command{Op: api.OpFocus, Target: p.ID})
	}
	if !m.enterCopyOn(h.Pane) {
		return nil
	}
	return m.copyMouse(tea.MouseWheelMsg(ev))
}
