package layout

import "fmt"

// Close removes pane id. Its share goes to the sibling before it, or to the
// sibling after it when it was first, so the other panes keep their size. A
// split left with one child is replaced by that child. Close unzooms the
// tree. The last pane cannot be closed: the caller closes the window instead.
func (t *Tree) Close(id PaneID) error {
	_, path, ok := t.find(id)
	if !ok {
		return fmt.Errorf("%w: %d", ErrNotFound, id)
	}
	if len(path) == 0 {
		return fmt.Errorf("%w: %d", ErrLastPane, id)
	}
	detachLeaf(path)
	t.Zoomed = 0
	return nil
}
