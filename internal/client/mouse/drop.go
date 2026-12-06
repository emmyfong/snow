package mouse

import (
	"strconv"

	"github.com/emmyfong/snow/internal/layout"
	"github.com/emmyfong/snow/pkg/api"
)

// ZoneKind is the operation a drop would perform.
type ZoneKind int

// Drop zone kinds.
const (
	NoZone   ZoneKind = iota // no valid drop
	SideZone                 // split a target pane on one side
	SwapZone                 // swap with a target pane
	EdgeZone                 // split the window at an edge
)

// Zone describes the command and the area to preview in layout coordinates.
type Zone struct {
	Kind   ZoneKind
	Target int
	Side   string
	Area   api.Rect
}

// ZoneAt finds the drop at x, y. Pane rectangles and the pointer are in
// layout coordinates, excluding the window bar and the reserved top header.
func ZoneAt(panes []api.PaneInfo, dragged, x, y, cols, rows int) Zone {
	if x < 0 || y < 0 || x >= cols || y >= rows {
		return Zone{}
	}
	window := api.Rect{W: cols, H: rows}
	switch {
	case y < 2:
		return splitZone(EdgeZone, 0, api.DirUp, window)
	case y >= rows-2:
		return splitZone(EdgeZone, 0, api.DirDown, window)
	case x < 4:
		return splitZone(EdgeZone, 0, api.DirLeft, window)
	case x >= cols-4:
		return splitZone(EdgeZone, 0, api.DirRight, window)
	}
	for _, p := range panes {
		r := p.Rect
		left, above := x-r.X, y-r.Y
		right, below := r.W-1-left, r.H-1-above
		if p.ID == dragged || min(left, right, above, below) < 0 {
			continue
		}
		h, v := min(left, right), min(above, below)
		if h*r.H <= v*r.W {
			if 4*h < r.W {
				side := api.DirLeft
				if right < left {
					side = api.DirRight
				}
				return splitZone(SideZone, p.ID, side, r)
			}
		} else if 4*v < r.H {
			side := api.DirUp
			if below < above {
				side = api.DirDown
			}
			return splitZone(SideZone, p.ID, side, r)
		}
		return Zone{Kind: SwapZone, Target: p.ID, Area: r}
	}
	return Zone{}
}

// splitZone estimates the two halves. The server checks the final layout
// after detaching the moved pane, which can change the target's size.
func splitZone(kind ZoneKind, target int, side string, r api.Rect) Zone {
	switch side {
	case api.DirLeft, api.DirRight:
		if r.W < 2*layout.MinTemplateCols+1 || r.H < layout.MinTemplateRows {
			return Zone{}
		}
		left := r.W / 2
		if side == api.DirRight {
			r.X += left + 1
			r.W -= left + 1
		} else {
			r.W = left
		}
	case api.DirUp, api.DirDown:
		if r.W < layout.MinTemplateCols || r.H < 2*layout.MinTemplateRows+1 {
			return Zone{}
		}
		top := r.H / 2
		if side == api.DirDown {
			r.Y += top + 1
			r.H -= top + 1
		} else {
			r.H = top
		}
	}
	return Zone{Kind: kind, Target: target, Side: side, Area: r}
}

// Command returns the move or swap for moved, or nil for NoZone.
func (z Zone) Command(moved int) *api.Command {
	args := map[string]string{}
	switch z.Kind {
	case SideZone, SwapZone:
		args[api.ArgWith] = strconv.Itoa(z.Target)
	case EdgeZone:
	default:
		return nil
	}
	if z.Kind == SwapZone {
		return &api.Command{Op: api.OpSwap, Target: moved, Args: args}
	}
	args[api.ArgDir] = z.Side
	return &api.Command{Op: api.OpMove, Target: moved, Args: args}
}
