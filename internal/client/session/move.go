package session

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/mouse"
)

// moveDrag holds the grip press and the latest pointer position.
type moveDrag struct {
	pane, window   int
	pressX, pressY int
	x, y           int
	moved          bool
	zone           mouse.Zone
}

func (m *Model) startMove(pane, x, y int) {
	m.move = &moveDrag{pane: pane, window: m.shown().Index, pressX: x, pressY: y, x: x, y: y}
}

func (m *Model) moveMotion(x, y int) {
	d := m.move
	d.x, d.y = x, y
	d.moved = d.moved || x != d.pressX || y != d.pressY
	m.syncMove()
}

func (m *Model) syncMove() {
	d := m.move
	if d == nil {
		return
	}
	w := m.shown()
	if w == nil || w.Index != d.window || m.paneByID(d.pane) == nil {
		m.move = nil
		return
	}
	if !d.moved {
		return
	}
	// The server reserves a header row before the layout canvas. The drop
	// math uses the canvas for both pane rectangles and pointer cells.
	panes := slices.Clone(w.Panes)
	cols, rows := 0, 0
	for i := range panes {
		r := &panes[i].Rect
		r.Y--
		cols, rows = max(cols, r.X+r.W), max(rows, r.Y+r.H)
	}
	d.zone = mouse.ZoneAt(panes, d.pane, d.x, d.y-m.areaTop()-1, min(cols, m.cols), min(rows, m.windowRows()-1))
}

func (m *Model) finishMove(ev tea.Mouse) {
	defer func() { m.move = nil }()
	if (ev.Button != tea.MouseLeft && ev.Button != tea.MouseNone) || !m.move.moved {
		return
	}
	m.moveMotion(ev.X, ev.Y)
	if d := m.move; d != nil {
		if cmd := d.zone.Command(d.pane); cmd != nil {
			m.send(cmd)
		}
	}
}
