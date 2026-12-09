package server

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/emmyfong/snow/internal/layout"
	"github.com/emmyfong/snow/pkg/api"
)

// ErrUnknownPreset is returned for a layout name not in api.LayoutPresets.
var ErrUnknownPreset = errors.New("unknown layout")

// presets are the Templates of api.LayoutPresets. A preset leaves out a
// kind that the server does not register.
var presets = map[string]layout.Template{
	"ide": {Axis: layout.Horizontal, Ratios: []float64{0.2, 0.5, 0.3}, Children: []layout.Template{
		{Kind: api.PaneSidebar},
		{Axis: layout.Vertical, Ratios: []float64{0.75, 0.25}, Children: []layout.Template{
			{Kind: api.PaneViewer}, {Kind: api.PaneTerminal},
		}},
		{Kind: api.PaneChat},
	}},
	"focus":  {Kind: api.PaneChat},
	"review": {Axis: layout.Horizontal, Ratios: []float64{0.5, 0.5}, Children: []layout.Template{{Kind: "viewer"}, {Kind: api.PaneChat}}},
}

// newLeaf is a pane a layout plan opens: its reserved ID and its kind.
type newLeaf struct {
	id   int
	kind string
}

// layoutPlan is what applying a preset to a window does, worked out
// before anything changes.
type layoutPlan struct {
	tree    *layout.Tree
	open    []newLeaf // panes to open, with IDs from st.nextPane up
	moved   []int     // panes of the window the preset does not hold
	skipped []string  // kinds the server cannot open
}

// presetTemplate returns the Template of preset name.
func presetTemplate(name string) (layout.Template, error) {
	tmpl, ok := presets[name]
	if !ok {
		names := make([]string, len(api.LayoutPresets))
		for i, p := range api.LayoutPresets {
			names[i] = p.Name
		}
		return layout.Template{}, fmt.Errorf("%w %q. The layouts are: %s", ErrUnknownPreset, name, strings.Join(names, ", "))
	}
	return tmpl, nil
}

// planLayout works out preset name for window w of sess, as planTemplate
// does.
func (st *state) planLayout(sess *session, w *window, name string) (layoutPlan, error) {
	tmpl, err := presetTemplate(name)
	if err != nil {
		return layoutPlan{}, err
	}
	return st.planTemplate(sess, w, tmpl, name)
}

// planTemplate works out tmpl, called name in errors, for window w of
// sess. It changes nothing. Existing panes fill the template's leaves of
// their kind, lowest ID first and plain terminals before agent ones, so a
// running chat and its shells keep going.
func (st *state) planTemplate(sess *session, w *window, tmpl layout.Template, name string) (layoutPlan, error) {
	var plan layoutPlan
	tmpl, ok := tmpl.Prune(func(kind string) bool {
		if st.srv.kinds.has(kind) {
			return true
		}
		if !slices.Contains(plan.skipped, kind) {
			plan.skipped = append(plan.skipped, kind)
		}
		return false
	})
	if !ok {
		return layoutPlan{}, fmt.Errorf("this server cannot open any pane of the %s layout", name)
	}

	byKind := map[string][]*pane{}
	for _, p := range w.panes {
		byKind[p.kind()] = append(byKind[p.kind()], p)
	}
	for _, ps := range byKind {
		slices.SortFunc(ps, func(a, b *pane) int {
			if (a.agent != "") != (b.agent != "") {
				if a.agent == "" {
					return -1
				}
				return 1
			}
			return cmp.Compare(a.id, b.id)
		})
	}
	next := st.nextPane
	var ids []layout.PaneID
	for _, kind := range tmpl.Kinds() {
		if ps := byKind[kind]; len(ps) > 0 {
			ids = append(ids, layout.PaneID(ps[0].id))
			byKind[kind] = ps[1:]
			continue
		}
		plan.open = append(plan.open, newLeaf{id: next, kind: kind})
		ids = append(ids, layout.PaneID(next))
		next++
	}
	for _, ps := range byKind {
		for _, p := range ps {
			plan.moved = append(plan.moved, p.id)
		}
	}
	slices.Sort(plan.moved)
	cols, rows := sess.area()
	tree, err := tmpl.Build(ids, cols, rows)
	if err != nil {
		return layoutPlan{}, err
	}
	plan.tree = tree
	return plan, nil
}

// applyLayout applies preset cmd.Args[ArgName] to the window holding pane
// cmd.Target, as planLayout plans it. New panes take the target pane's
// profile and folder. Panes the preset does not hold move to a new window
// named after the first moved pane, which is not shown; nothing closes. On
// an error the window is unchanged. notice reports moved panes and kinds
// the server skipped.
func (st *state) applyLayout(sess *session, cmd *api.Command) (notice string, err error) {
	w, target := sess.findPane(cmd.Target)
	if target == nil {
		return "", fmt.Errorf("no pane %d", cmd.Target)
	}
	name := cmd.Args[api.ArgName]
	tmpl, err := presetTemplate(name)
	if err != nil {
		return "", err
	}
	profile, dir := st.newPaneArgs(sess, cmd, target.id)
	return st.applyTemplate(sess, w, tmpl, name, profile, dir)
}

// applyTemplate applies tmpl, called name in messages, to window w as
// planTemplate plans it. New panes start with profile in dir. Panes the
// template does not hold move to a new background window named after its
// first pane; nothing closes. On an error the window is unchanged.
func (st *state) applyTemplate(sess *session, w *window, tmpl layout.Template, name, profile, dir string) (notice string, err error) {
	plan, err := st.planTemplate(sess, w, tmpl, name)
	if err != nil {
		return "", err
	}
	cols, rows := sess.area()
	rects := layout.Rects(plan.tree, cols, rows).Panes
	// The IDs stay used even when an open fails: a closed pane's exit is
	// matched by ID, and must not find a later pane.
	st.nextPane += len(plan.open)
	opened := map[int]*pane{}
	for _, leaf := range plan.open {
		r := rects[layout.PaneID(leaf.id)]
		p, err := st.openPane(leaf.id, r.W, r.H, leaf.kind, profile, dir, 0)
		if err != nil {
			for _, o := range opened {
				st.closePane(o)
			}
			return "", fmt.Errorf("open %s pane: %w", leaf.kind, err)
		}
		opened[leaf.id] = p
	}

	var notices []string
	if len(plan.moved) > 0 {
		windowName := w.panes[plan.moved[0]].name()
		st.moveToWindow(sess, w, plan.moved, windowName)
		paneWord := "panes"
		if len(plan.moved) == 1 {
			paneWord = "pane"
		}
		notices = append(notices, fmt.Sprintf("Moved %d %s to a new window: %s.", len(plan.moved), paneWord, windowName))
	}
	for _, leaf := range plan.open {
		p := opened[leaf.id]
		w.panes[leaf.id] = p
	}
	w.tree = plan.tree
	if _, kept := w.panes[w.focused]; !kept {
		w.focused = int(plan.tree.Panes()[0])
		if id, ok := w.paneOfKind(api.PaneChat); ok {
			w.focused = id
		}
	}
	w.compactIDE = false
	if name == "ide" {
		if id, ok := w.paneOfKind(api.PaneSidebar); ok {
			w.focused = id
			if sidebar, ok := w.panes[id].side.(*sidebarPane); ok {
				sidebar.view = api.PaneFiles
				w.panes[id].sideRev++
			}
			w.compactIDE = len(w.panes) == 4 && (sess.cols < 100 || sess.rows < 28)
			w.showChat, w.showTerminal = false, false
		}
	}
	if len(plan.skipped) > 0 {
		notices = append(notices, fmt.Sprintf("Snow cannot open these panes yet, so the %s layout leaves them out: %s.", name, strings.Join(plan.skipped, ", ")))
	}
	for _, leaf := range plan.open {
		st.notePaneChat(sess, opened[leaf.id])
	}
	return strings.Join(notices, " "), nil
}

// moveToWindow takes panes ids out of window w and puts them side by side
// in a new window named name, at the lowest free index. The shown window
// stays shown. The caller replaces w's tree.
func (st *state) moveToWindow(sess *session, w *window, ids []int, name string) {
	nw := &window{index: sess.freeIndex(), name: name, tree: layout.New(layout.PaneID(ids[0])), panes: map[int]*pane{}, focused: ids[0]}
	for i, id := range ids {
		nw.panes[id] = w.panes[id]
		delete(w.panes, id)
		if i > 0 {
			// Split cannot fail here: the previous pane is in the tree and
			// id is not.
			_ = nw.tree.Split(layout.PaneID(ids[i-1]), layout.Right, layout.PaneID(id))
		}
	}
	if len(ids) > 1 {
		_ = nw.tree.Even(layout.PaneID(ids[0]))
	}
	sess.windows = append(sess.windows, nw)
	slices.SortFunc(sess.windows, func(a, b *window) int { return a.index - b.index })
}
