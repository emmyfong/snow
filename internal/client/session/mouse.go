package session

import (
	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/mouse"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

// grab is the pane that a held mouse button belongs to. A program that asked
// for the mouse keeps getting the motion and the release even when the
// pointer leaves its pane, as in any terminal.
type grab struct {
	pane   int
	button string
}

// ownClick is a left press in a pane the client draws, kept until the
// button is released. A press that moves over text is a selection, so it
// sends no click.
type ownClick struct {
	pane, x, y int // the pane and the cell pressed, in pane coordinates
	prepared   func() (api.Message, string)
}

// mouseMsg handles one mouse event. Clicks pick what they hit: a tab selects
// its window, a border starts a resize drag, and a pane takes the focus. A
// pane whose program asked for the mouse also gets the event, so htop sees
// the click that focuses it. The wheel goes to the pane under the pointer.
func (m *Model) mouseMsg(msg tea.MouseMsg) tea.Cmd {
	// Copy mode takes the mouse first: no border drag or focus change may
	// start while it is open.
	if m.copy != nil && m.layout != nil {
		return m.copyMouse(msg)
	}
	if m.menu != nil {
		return m.menuMouse(msg)
	}
	if m.switcher != nil {
		return m.switcherMouse(msg)
	}
	if m.authPick != nil {
		return m.authMouse(msg)
	}
	if m.modelPick != nil {
		return m.modelMouse(msg)
	}
	if m.over != nil {
		return m.overMouse(msg)
	}
	if m.prompt != nil {
		return m.promptMouse(msg)
	}
	if m.confirm != nil {
		m.confirmMouse(msg)
		return nil
	}
	if m.modal() {
		return nil
	}
	if m.shellStartupPending() {
		return nil
	}
	ev := msg.Mouse()
	switch msg.(type) {
	case tea.MouseClickMsg:
		m.endPrefix()
		// A release can be lost, so every press starts clean.
		m.drag, m.grab, m.dragFrom, m.ownPress = nil, nil, nil, nil
		if m.move != nil {
			m.move = nil
			return nil
		}
		return m.mousePress(ev)
	case tea.MouseMotionMsg:
		if m.move != nil {
			if ev.Button == tea.MouseLeft {
				m.moveMotion(ev.X, ev.Y)
			}
			return nil
		}
		if m.dragFrom != nil && ev.Button == tea.MouseLeft {
			return m.dragToCopy(ev)
		}
		m.mouseMotion(ev)
	case tea.MouseReleaseMsg:
		if m.move != nil {
			m.finishMove(ev)
			return nil
		}
		m.dragFrom = nil
		return m.mouseRelease(ev)
	case tea.MouseWheelMsg:
		if m.move != nil {
			return nil
		}
		return m.mouseWheel(ev)
	}
	return nil
}

// hit says what lies under a screen cell.
func (m *Model) hit(x, y int) mouse.Hit {
	var panes []api.PaneInfo
	if w := m.shown(); w != nil {
		panes = w.Panes
	}
	if y == 0 {
		_, spans := ui.WindowBarRow(m.theme, m.windowBarOptions())
		for _, span := range spans {
			if x < span.X || x >= span.X+span.W {
				continue
			}
			switch span.Kind {
			case ui.TopBarSession:
				return mouse.Hit{Kind: mouse.Session}
			case ui.TopBarTab:
				return mouse.Hit{Kind: mouse.Tab, Window: span.Index}
			case ui.TopBarTabClose:
				return mouse.Hit{Kind: mouse.TabClose, Window: span.Index}
			case ui.TopBarNewWindow:
				return mouse.Hit{Kind: mouse.NewWindowButton}
			case ui.TopBarNeedsYou:
				return mouse.Hit{Kind: mouse.NeedsYouButton}
			case ui.TopBarMenu:
				return mouse.Hit{Kind: mouse.MenuButton}
			}
		}
		return mouse.Hit{Kind: mouse.Bar}
	}
	if y == m.rows-1 {
		return mouse.Hit{Kind: mouse.Bar}
	}
	return mouse.HitTest(panes, mouse.Span{}, nil, x, y-m.areaTop(), m.cols, m.rows-m.areaTop())
}

// syncDrag keeps a border drag in step with a new layout and ends it when
// its panes are gone.
func (m *Model) syncDrag() {
	m.syncMove()
	if m.drag == nil {
		return
	}
	var panes []api.PaneInfo
	if w := m.shown(); w != nil {
		panes = w.Panes
	}
	if !m.drag.Sync(panes) {
		m.drag = nil
	}
}

// paneByID returns the pane with id in the shown window, or nil.
func (m *Model) paneByID(id int) *api.PaneInfo {
	w := m.shown()
	if w == nil {
		return nil
	}
	for i := range w.Panes {
		if w.Panes[i].ID == id {
			return &w.Panes[i]
		}
	}
	return nil
}

// apiButton names a button for the protocol, or "" for one it has no name for.
func apiButton(b tea.MouseButton) string {
	switch b {
	case tea.MouseLeft:
		return api.ButtonLeft
	case tea.MouseMiddle:
		return api.ButtonMiddle
	case tea.MouseRight:
		return api.ButtonRight
	case tea.MouseWheelUp:
		return api.ButtonWheelUp
	case tea.MouseWheelDown:
		return api.ButtonWheelDown
	case tea.MouseNone:
		return api.ButtonNone
	}
	return ""
}
