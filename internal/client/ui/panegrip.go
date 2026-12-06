package ui

const minGripRun = 4

// PaneGrip is the cell of the grip for panes[Index] in the window area.
type PaneGrip struct {
	Index int
	X, Y  int
}

// PaneGrips lists the panes whose first straight header run fits a grip.
func PaneGrips(panes []WindowPane, width, height int) []PaneGrip {
	if width <= 0 || height <= 0 {
		return nil
	}
	g := newGrid(WindowOptions{Width: width, Height: height, Panes: panes})
	var grips []PaneGrip
	for i, p := range panes {
		if grip, ok := paneGrip(i, p.Y-1, g.topSegments(p)); ok {
			grips = append(grips, grip)
		}
	}
	return grips
}

func paneGrip(index, y int, segments [][2]int) (PaneGrip, bool) {
	if len(segments) == 0 || segments[0][1]-segments[0][0] < minGripRun {
		return PaneGrip{}, false
	}
	return PaneGrip{Index: index, X: segments[0][0], Y: y}, true
}
