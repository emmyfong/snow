package layout

import "slices"

// detachLeaf transfers the detached pane's share to its nearest sibling.
func detachLeaf(path []step) {
	last := path[len(path)-1]
	p, i := last.split, last.index
	share := p.Ratios[i]
	p.Children = slices.Delete(p.Children, i, i+1)
	p.Ratios = slices.Delete(p.Ratios, i, i+1)
	p.Ratios[max(i-1, 0)] += share
	if len(p.Children) == 1 {
		// Overwriting this node leaves its share in the parent intact.
		*p = *p.Children[0]
	}
}
