package layout

import "fmt"

// Move puts id beside target on side d. A move to the same place keeps the
// current ratios and zoom.
func (t *Tree) Move(id, target PaneID, d Direction) error {
	_, err := t.moveBeside(id, target, d)
	return err
}

func (t *Tree) moveBeside(id, target PaneID, d Direction) (bool, error) {
	path, err := t.movePath(id, d)
	if err != nil {
		return false, err
	}
	if id == target {
		return false, fmt.Errorf("%w: %d", ErrSamePane, id)
	}
	leaf, _, ok := t.find(target)
	if !ok {
		return false, fmt.Errorf("%w: %d", ErrNotFound, target)
	}
	if len(path) == 0 {
		return false, ErrLastPane
	}
	last := path[len(path)-1]
	if len(last.split.Children) == 2 && last.split.Axis == d.axis() &&
		last.split.Children[1-last.index] == leaf && (last.index == 1) == d.forward() {
		return false, nil
	}
	detachLeaf(path)
	return true, t.Split(target, d, id)
}

func (t *Tree) movePath(id PaneID, d Direction) ([]step, error) {
	if !d.valid() {
		return nil, fmt.Errorf("%w: %d", ErrInvalidDirection, d)
	}
	_, path, ok := t.find(id)
	if !ok {
		return nil, fmt.Errorf("%w: %d", ErrNotFound, id)
	}
	return path, nil
}

// MoveWithin puts id beside target and checks the pane sizes before applying
// the change.
func (t *Tree) MoveWithin(id, target PaneID, d Direction, cols, rows int) error {
	trial := t.clone()
	changed, err := trial.moveBeside(id, target, d)
	if err != nil || !changed {
		return err
	}
	return t.applyMove(trial, id, Rect{W: cols, H: rows})
}

// MoveToEdgeWithin puts id on side d of the whole window and checks the pane
// sizes before applying the change.
func (t *Tree) MoveToEdgeWithin(id PaneID, d Direction, cols, rows int) error {
	trial := t.clone()
	path, err := trial.movePath(id, d)
	if err != nil {
		return err
	}
	if len(path) == 0 {
		return ErrLastPane
	}
	win := Rect{W: cols, H: rows}
	if spansMoveEdge(place(t.Root, win).Panes[id], win, d) {
		return nil
	}
	detachLeaf(path)
	children := []*Node{{Pane: id}, trial.Root}
	if d.forward() {
		children[0], children[1] = children[1], children[0]
	}
	trial.Root = &Node{Axis: d.axis(), Ratios: []float64{0.5, 0.5}, Children: children}
	trial.Zoomed = 0
	return t.applyMove(trial, id, win)
}

func spansMoveEdge(r, win Rect, d Direction) bool {
	switch d {
	case Left:
		return r.X == 0 && r.H == win.H
	case Right:
		return r.X+r.W == win.W && r.H == win.H
	case Up:
		return r.Y == 0 && r.W == win.W
	default:
		return r.Y+r.H == win.H && r.W == win.W
	}
}

func (t *Tree) applyMove(trial *Tree, moved PaneID, win Rect) error {
	win.W, win.H = max(win.W, 0), max(win.H, 0)
	before, after := place(t.Root, win).Panes, place(trial.Root, win).Panes
	for _, id := range trial.Panes() {
		old, now := before[id], after[id]
		small := now.W < MinTemplateCols || now.H < MinTemplateRows
		if small && (id == moved || now.W < old.W || now.H < old.H) {
			return fmt.Errorf("%w: pane %d would be %dx%d, minimum %dx%d",
				ErrTooSmall, id, now.W, now.H, MinTemplateCols, MinTemplateRows)
		}
	}
	*t = *trial
	return nil
}
