package session

import (
	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/mouse"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

func (m *Model) mousePress(ev tea.Mouse) tea.Cmd {
	if ev.Button == tea.MouseLeft {
		panes := m.paneFrames()
		for _, grip := range ui.PaneGrips(panes, m.cols, m.windowRows()) {
			if ev.X == grip.X && ev.Y-m.areaTop() == grip.Y {
				m.startMove(m.shown().Panes[grip.Index].ID, ev.X, ev.Y)
				return nil
			}
		}
		for _, b := range ui.PaneButtons(panes, m.cols, m.windowRows()) {
			if ev.Y-m.areaTop() == b.Y && ev.X >= b.X && ev.X < b.X+b.W {
				return m.run(b.Action, tea.Key{})
			}
		}
	}
	h := m.hit(ev.X, ev.Y)
	switch h.Kind {
	case mouse.Session:
		if ev.Button == tea.MouseLeft {
			return m.run("sessions", tea.Key{})
		}
	case mouse.NewWindowButton:
		if ev.Button == tea.MouseLeft {
			return m.openNewWindow()
		}
	case mouse.MenuButton:
		if ev.Button == tea.MouseLeft {
			m.openWindowMenu()
		}
	case mouse.NeedsYouButton:
		if ev.Button == tea.MouseLeft {
			return m.run("inbox", tea.Key{})
		}
	case mouse.Tab:
		switch ev.Button {
		case tea.MouseLeft:
			m.send(&api.Command{Op: api.OpSelectWindow, Target: h.Window})
		case tea.MouseMiddle:
			m.confirmCloseWindowAt(h.Window)
		}
	case mouse.TabClose:
		switch ev.Button {
		case tea.MouseLeft, tea.MouseMiddle:
			m.confirmCloseWindowAt(h.Window)
		}
	case mouse.Border:
		if ev.Button == tea.MouseLeft {
			m.drag = mouse.StartDrag(h, ev.X, ev.Y-m.areaTop())
		}
	case mouse.Pane:
		p := m.paneByID(h.Pane)
		if p == nil {
			return nil
		}
		if (ev.Button == tea.MouseLeft || ev.Button == tea.MouseRight) && !p.Focused {
			m.send(&api.Command{Op: api.OpFocus, Target: p.ID})
		}
		if o := m.own[p.ID]; o != nil {
			switch ev.Button {
			case tea.MouseLeft:
				// A click waits for the release: a press that moves is a
				// selection, not a click.
				press := &ownClick{pane: p.ID, x: h.X, y: h.Y}
				if snapshotter, ok := o.(interface {
					prepareClick(x, y int) func() (api.Message, string)
				}); ok {
					press.prepared = snapshotter.prepareClick(h.X, h.Y)
				}
				m.ownPress = press
			case tea.MouseRight:
				m.openMenu(ev.X, ev.Y-m.areaTop())
			}
			return nil
		}
		st := m.panes[p.ID]
		wantsMouse := st != nil && st.mouse
		// A program that uses the mouse gets the right click too; Ctrl keeps
		// the menu reachable inside it.
		if ev.Button == tea.MouseRight && (!wantsMouse || ev.Mod.Contains(tea.ModCtrl)) {
			m.openMenu(ev.X, ev.Y-m.areaTop())
			return nil
		}
		if ev.Button == tea.MouseLeft && !wantsMouse {
			m.startPaneDrag(p.ID, h.X, h.Y)
		}
		if wantsMouse {
			if b := apiButton(ev.Button); b != "" {
				m.send(&api.Mouse{Pane: p.ID, X: h.X, Y: h.Y, Button: b, Action: api.ActionPress})
				m.grab = &grab{pane: p.ID, button: b}
			}
		}
	}
	return nil
}
