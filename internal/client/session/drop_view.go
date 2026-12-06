package session

import (
	"github.com/emmyfong/snow/internal/client/mouse"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

func (m *Model) overlayDrop(content string) string {
	if m.move == nil || m.move.zone.Kind == mouse.NoZone {
		return content
	}
	z := m.move.zone
	r := z.Area
	preview := ui.DropZone(m.theme, ui.DropZoneOptions{Width: r.W, Height: r.H, Label: m.dropLabel(z)})
	return ui.Overlay(content, preview, r.X, r.Y+1)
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
