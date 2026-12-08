package session

import (
	"github.com/emmyfong/snow/internal/client/mouse"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

func (m *Model) overlayDrop(content string) string {
	if m.move == nil || !m.move.moved {
		return content
	}
	z := m.move.zone
	labelRow := -1
	if z.Kind != mouse.NoZone {
		r := z.Area
		preview := ui.DropZone(m.theme, ui.DropZoneOptions{Width: r.W, Height: r.H, Label: m.dropLabel(z)})
		content = ui.Overlay(content, preview, r.X, r.Y+1)
		labelRow = r.Y + 1 + r.H/2
	}
	return m.overlayMovePointer(content, labelRow)
}

func (m *Model) overlayMovePointer(content string, labelRow int) string {
	d := m.move
	y, rows := d.y-m.areaTop(), m.windowRows()
	if y < 1 || y >= rows || d.x < 0 || d.x >= m.cols {
		return content
	}
	// Move the marker off the line that names the drop.
	if y == labelRow {
		if y+1 < rows {
			y++
		} else if y > 1 {
			y--
		} else {
			return content
		}
	}
	marker := ui.DropPointer(m.theme)
	width, _ := ui.Size(marker)
	x := d.x + 1
	if x+width > m.cols {
		x = d.x - width
	}
	if x < 0 {
		return content
	}
	return ui.Overlay(content, marker, x, y)
}

func (m *Model) dropLabel(z mouse.Zone) string {
	if z.Kind == mouse.EdgeZone {
		switch z.Side {
		case api.DirUp:
			return "window top edge"
		case api.DirDown:
			return "window bottom edge"
		default:
			return "window " + z.Side + " edge"
		}
	}
	p := m.paneByID(z.Target)
	if p == nil {
		return ""
	}
	name := paneDisplayName(*p)
	switch {
	case z.Kind == mouse.SwapZone:
		return "swap with " + name
	case z.Side == api.DirUp:
		return "above " + name
	case z.Side == api.DirDown:
		return "below " + name
	default:
		return z.Side + " of " + name
	}
}
