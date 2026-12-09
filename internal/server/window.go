package server

import (
	"errors"
	"slices"

	"github.com/emmyfong/snow/internal/layout"
	"github.com/emmyfong/snow/pkg/api"
)

// barRows reserves the window bar and status line. Panes are laid out in
// the rows between them.
const barRows = 2

// paneHeaderRows adds the missing top edge. Internal dividers serve as the
// other panes' headers, so the layout tree needs only this one extra row.
const paneHeaderRows = 1

// window is one tab of a session: a layout tree and the panes in it.
type window struct {
	compactIDE             bool
	showTerminal, showChat bool
	index                  int
	name                   string
	tree                   *layout.Tree
	panes                  map[int]*pane
	focused                int  // pane ID
	ephemeral              bool // official sign-in view; no layout or transcript is saved
}

// visibleTree projects a compact IDE without removing panes from its saved layout.
func (w *window) visibleTree() *layout.Tree {
	if !w.compactIDE || w.tree.Zoomed != 0 {
		return w.tree
	}
	var hidden []layout.PaneID
	for id, p := range w.panes {
		if id != w.focused && ((p.kind() == api.PaneChat && !w.showChat) || (p.kind() == api.PaneTerminal && !w.showTerminal)) {
			hidden = append(hidden, layout.PaneID(id))
		}
	}
	return w.tree.Without(hidden)
}

// area is the layout canvas below the window bar and top pane header,
// and above the status line. Pane terminal sizes use this canvas.
func (sess *session) area() (cols, rows int) {
	return sess.cols, max(sess.rows-barRows-paneHeaderRows, 1)
}

// window returns the window with index, or nil.
func (sess *session) window(index int) *window {
	for _, w := range sess.windows {
		if w.index == index {
			return w
		}
	}
	return nil
}

// shown returns the active window.
func (sess *session) shown() *window { return sess.window(sess.active) }

// freeIndex returns the lowest window index not in use, starting at 0 as in
// tmux.
func (sess *session) freeIndex() int {
	for i := 0; ; i++ {
		if sess.window(i) == nil {
			return i
		}
	}
}

// findPane returns the window and pane with ID id, or nils.
func (sess *session) findPane(id int) (*window, *pane) {
	for _, w := range sess.windows {
		if p, ok := w.panes[id]; ok {
			return w, p
		}
	}
	return nil, nil
}

// openPane starts a new pane of kind: a terminal running profile in dir,
// a chat in dir opened from a pane running profile, or a side pane of a
// registered kind in dir. A side pane checks its folder itself, off the
// model goroutine.
// openPane starts a pane of kind for a window. from is the pane it opens
// from, whose chat conversation a conversation-bound pane follows, or 0.
func (st *state) openPane(id, cols, rows int, kind, profile, dir string, from int) (*pane, error) {
	switch kind {
	case api.PaneChat:
		if p, ok, err := st.takePrestarted(id, profile, dir); ok {
			return p, err
		}
		return st.srv.startChat(id, profile, dir, st.defaultModel, st.defaultEffort)
	case "", api.PaneTerminal:
		return st.srv.startPane(id, cols, rows, profile, dir, "")
	}
	return st.srv.openSide(st, id, kind, profile, dir, "", from)
}

// newWindow starts a window with one pane of kind, as openPane does, adds
// it to sess at the lowest free index, and shows it.
func (st *state) newWindow(sess *session, kind, profile, dir string) (*window, error) {
	return st.newWindowWith(sess, func(id, cols, rows int) (*pane, error) {
		return st.openPane(id, cols, rows, kind, profile, dir, 0)
	})
}

// newWindowWith is newWindow with the pane open makes.
func (st *state) newWindowWith(sess *session, open func(id, cols, rows int) (*pane, error)) (*window, error) {
	cols, rows := sess.area()
	id := st.nextPane
	p, err := open(id, cols, rows)
	if err != nil {
		return nil, err
	}
	st.nextPane++
	return st.addWindow(sess, p, false), nil
}

func (st *state) addWindow(sess *session, p *pane, ephemeral bool) *window {
	w := &window{
		index:     sess.freeIndex(),
		name:      p.name(),
		tree:      layout.New(layout.PaneID(p.id)),
		panes:     map[int]*pane{p.id: p},
		focused:   p.id,
		ephemeral: ephemeral,
	}
	sess.windows = append(sess.windows, w)
	slices.SortFunc(sess.windows, func(a, b *window) int { return a.index - b.index })
	sess.active = w.index
	st.notePaneChat(sess, p)
	return w
}

// splitPane splits pane target of w on side d and opens a pane of kind in
// it, as openPane does; the new pane gets the focus. A split that would
// make a pane too small, or a pane that fails to start, leaves the window
// unchanged.
func (st *state) splitPane(sess *session, w *window, target int, d layout.Direction, kind, profile, dir string) error {
	cols, rows := sess.area()
	id := st.nextPane
	zoomed := w.tree.Zoomed // Split unzooms; a failed start puts it back
	if err := w.tree.SplitWithin(layout.PaneID(target), d, layout.PaneID(id), cols, rows); err != nil {
		return err
	}
	r := layout.Rects(w.tree, cols, rows).Panes[layout.PaneID(id)]
	p, err := st.openPane(id, r.W, r.H, kind, profile, dir, target)
	if err != nil {
		// The split succeeded on a tree with more than one pane, so closing
		// the new pane cannot fail.
		_ = w.tree.Close(layout.PaneID(id))
		w.tree.Zoomed = zoomed
		return err
	}
	st.nextPane++
	w.panes[id] = p
	w.focused = id
	st.notePaneChat(sess, p)
	return nil
}

// removePane closes pane id of w and takes it out of the tree. The last pane
// closes the window instead.
func (st *state) removePane(sess *session, w *window, id int) {
	p := w.panes[id]
	order := w.tree.Panes()
	err := w.tree.Close(layout.PaneID(id))
	if errors.Is(err, layout.ErrLastPane) {
		st.removeWindow(sess, w)
		return
	}
	delete(w.panes, id)
	st.closePane(p)
	if w.focused == id {
		// Focus the pane that came before the closed one, as tmux does when
		// the last-active pane is gone.
		i := max(slices.Index(order, layout.PaneID(id))-1, 0)
		w.focused = int(w.tree.Panes()[min(i, len(w.tree.Panes())-1)])
	}
}

// removeWindow closes w and its panes. The next window is shown, or the
// previous one when w was last. The last window ends the session.
func (st *state) removeWindow(sess *session, w *window) {
	i := slices.Index(sess.windows, w)
	sess.windows = slices.Delete(sess.windows, i, i+1)
	for _, p := range w.panes {
		st.closePane(p)
	}
	if len(sess.windows) == 0 {
		st.endSession(sess)
		return
	}
	if sess.active == w.index {
		sess.active = sess.windows[min(i, len(sess.windows)-1)].index
	}
}

// closePane stops p's program, or interrupts its chat's turn, without
// blocking the model goroutine (ADR 0007): Close waits for the program and
// the pane's goroutines, and a chat's Close waits for its events, which
// go through the model goroutine. The pane is already gone from the state,
// and its exit notice and events then find nothing. A chat's conversation
// file stays. Server.Close waits for these closes.
func (st *state) closePane(p *pane) {
	p.closed.Store(true)
	st.srv.closing.Add(1)
	log := st.srv.log
	released := st.srv.releasing(p)
	go func() {
		defer st.srv.closing.Done()
		defer released()
		if err := p.close(); err != nil {
			log.Warn("pane close", "pane", p.id, "err", err)
		}
	}()
}

// relayout resizes every visible pane of sess to its rectangle. Panes hidden
// by zoom keep their size until they show again.
func (st *state) relayout(sess *session) {
	cols, rows := sess.area()
	for _, w := range sess.windows {
		for id, r := range layout.Rects(w.visibleTree(), cols, rows).Panes {
			p := w.panes[int(id)]
			if p.term == nil {
				continue // a chat pane draws to any size on the client
			}
			if c, r2 := p.term.Size(); c == max(r.W, 1) && r2 == max(r.H, 1) {
				continue
			}
			if err := p.term.Resize(max(r.W, 1), max(r.H, 1)); err != nil {
				st.srv.log.Warn("resize pane", "session", sess.name, "pane", id, "err", err)
			}
		}
	}
}
