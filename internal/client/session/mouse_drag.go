package session

import (
	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/pkg/api"
)

func (m *Model) mouseMotion(ev tea.Mouse) {
	if m.ownPress != nil {
		// The pointer moved with the button held: the user is selecting
		// text, so the press is not a click.
		m.ownPress = nil
		return
	}
	if m.drag != nil {
		if cmd := m.drag.Move(ev.X, ev.Y-m.areaTop()); cmd != nil {
			m.send(cmd)
		}
		return
	}
	if m.grab != nil {
		m.sendGrabbed(ev, api.ActionMotion)
	}
}

func (m *Model) mouseRelease(ev tea.Mouse) tea.Cmd {
	m.drag = nil
	var cmd tea.Cmd
	if c := m.ownPress; c != nil {
		m.ownPress = nil
		if o := m.own[c.pane]; o != nil {
			var msg api.Message
			var note string
			if c.prepared != nil {
				msg, note = c.prepared()
			} else {
				msg, note = o.Click(c.x, c.y)
			}
			cmd = m.ownResult(c.pane, o, msg, note)
		}
	}
	if m.grab != nil {
		m.sendGrabbed(ev, api.ActionRelease)
		m.grab = nil
	}
	return cmd
}

// sendGrabbed sends a motion or release to the grabbed pane, with the
// pointer held inside it.
func (m *Model) sendGrabbed(ev tea.Mouse, action string) {
	p := m.paneByID(m.grab.pane)
	if p == nil {
		m.grab = nil
		return
	}
	x := min(max(ev.X-p.Rect.X, 0), max(p.Rect.W-1, 0))
	y := min(max(ev.Y-p.Rect.Y-m.areaTop(), 0), max(p.Rect.H-1, 0))
	m.send(&api.Mouse{Pane: p.ID, X: x, Y: y, Button: m.grab.button, Action: action})
}
