package server

import (
	"cmp"
	"errors"
	"fmt"

	"github.com/emmyfong/snow/internal/layout"
	"github.com/emmyfong/snow/pkg/api"
)

// directions maps the protocol's directions to the layout's.
var directions = map[string]layout.Direction{
	api.DirLeft: layout.Left, api.DirRight: layout.Right, api.DirUp: layout.Up, api.DirDown: layout.Down,
}

// opposite maps each direction to the one facing it.
var opposite = map[layout.Direction]layout.Direction{
	layout.Left: layout.Right, layout.Right: layout.Left, layout.Up: layout.Down, layout.Down: layout.Up,
}

// command applies cmd to c's session and sends the new layout to every
// client of the session. A command that fails changes nothing and is
// answered with an error.
func (st *state) command(c *client, cmd *api.Command) {
	sess, ok := st.sessions[c.session]
	if !ok || c.dropped {
		return
	}
	if err := cmd.Validate(); err != nil {
		st.enqueue(c, &api.Error{Code: api.CodeBadCommand, Message: err.Error()})
		return
	}
	if cmd.Args[api.ArgAgent] != "" {
		st.agentSplit(c, sess, cmd)
		return
	}
	if cmd.Op == api.OpAgentNew {
		st.agentNew(c, sess, cmd)
		return
	}
	if cmd.Op == api.OpClose && cmd.Args[api.ArgWorktree] == api.WorktreeRemove {
		st.closeAgent(c, sess, cmd)
		return
	}
	st.runWithSecrets(c, sess, cmd)
}

// run applies a validated cmd to sess, as command does.
func (st *state) run(c *client, sess *session, cmd *api.Command) {
	switch cmd.Op {
	case api.OpCloseWindow:
		if w := sess.window(cmd.Target); w != nil && w.otherViewerEdits(c) {
			st.enqueue(c, &api.Error{Code: api.CodeCommandFailed, Message: errOtherViewerEdits.Error()})
			return
		}
	case api.OpClose:
		if _, p := sess.findPane(cmd.Target); p != nil {
			if v, ok := p.side.(*viewerPane); ok && v.otherEdits(c, "") {
				st.enqueue(c, &api.Error{Code: api.CodeCommandFailed, Message: errOtherViewerEdits.Error()})
				return
			}
		}
	}
	if st.deferRuntimeClose(c, sess, cmd) {
		return
	}
	var notice string
	var requestedProfile, requestedFolder string
	if cmd.Op == api.OpNewWindow || cmd.Op == api.OpSplit || cmd.Op == api.OpOpen {
		if cmd.Op == api.OpNewWindow {
			requestedProfile, requestedFolder = st.newWindowArgs(sess, cmd)
		} else {
			requestedProfile, requestedFolder = st.newPaneArgs(sess, cmd, cmd.Target)
		}
	}
	firstNewPane := st.nextPane
	var err error
	if cmd.Op == api.OpLayout {
		notice, err = st.applyLayout(sess, cmd)
	} else {
		err = st.apply(sess, cmd)
	}
	if err != nil {
		st.enqueue(c, &api.Error{Code: api.CodeCommandFailed, Message: err.Error()})
		return
	}
	if notice == "" && st.nextPane > firstNewPane && requestedFolder != "" && folderNoticePaneKind(cmd.Args[api.ArgKind]) {
		notice = st.srv.paneFolderNotice(requestedProfile, requestedFolder)
	}
	if notice != "" {
		st.enqueue(c, &api.Error{Code: api.CodeNotice, Message: notice})
	}
	if _, ok := st.sessions[sess.name]; !ok {
		return // the command closed the last window
	}
	// Clients drop the screens of panes a layout hides (zoom, another
	// window), so every change resends the visible screens. Commands come
	// at human speed, so the cost is small.
	st.repaint(sess)
	st.changed(sess)
	if changesTree[cmd.Op] {
		st.rememberLayout(sess)
	}
}

func folderNoticePaneKind(kind string) bool {
	switch kind {
	case "", api.PaneTerminal, api.PaneChat:
		return true
	default:
		return false
	}
}

// changesTree lists the commands that change a window's layout. Only they
// save the project layout, so a focus after a restore that did not fit
// keeps the layout the project saved.
var changesTree = map[string]bool{
	api.OpMove:  true,
	api.OpSplit: true, api.OpClose: true, api.OpCloseWindow: true, api.OpResize: true, api.OpSwap: true,
	api.OpZoom: true, api.OpEven: true, api.OpNewWindow: true, api.OpOpen: true, api.OpLayout: true,
}

// apply performs one validated command on sess.
func (st *state) apply(sess *session, cmd *api.Command) error {
	if cmd.Op == api.OpOpenFile {
		return st.openFile(sess, cmd)
	}
	switch cmd.Op {
	case api.OpNewWindow:
		profile, dir := st.newWindowArgs(sess, cmd)
		if cmd.Args[api.ArgProfile] != "" && cmd.Args[api.ArgCheckFolder] == "true" {
			distro, _ := st.srv.profileDistro(profile)
			if problem := folderProblem(dir, distro); problem != "" {
				return errors.New(problem)
			}
		}
		if cmd.Args[api.ArgHostShell] == "true" {
			if st.srv.launch.shell == nil {
				return errors.New("server: host shell selection is unavailable with custom profiles")
			}
			host, ok := st.srv.launch.shell(profile)
			if !ok {
				return fmt.Errorf("%w: shell for profile %q is unavailable", ErrUnknownProfile, profile)
			}
			profile = host.Name
		}
		_, err := st.newWindow(sess, cmd.Args[api.ArgKind], profile, dir)
		return err
	case api.OpRenameWindow, api.OpSelectWindow, api.OpCloseWindow:
		w := sess.window(cmd.Target)
		if w == nil {
			return fmt.Errorf("no window %d", cmd.Target)
		}
		switch cmd.Op {
		case api.OpRenameWindow:
			w.name = cmd.Args[api.ArgName]
		case api.OpSelectWindow:
			sess.active = w.index
		default:
			st.removeWindow(sess, w)
		}
		return nil
	case api.OpNextWindow, api.OpPrevWindow:
		step := 1
		if cmd.Op == api.OpPrevWindow {
			step = -1
		}
		for i, w := range sess.windows {
			if w.index == sess.active {
				sess.active = sess.windows[(i+step+len(sess.windows))%len(sess.windows)].index
				return nil
			}
		}
		return nil
	}
	w, p := sess.findPane(cmd.Target)
	if p == nil {
		return fmt.Errorf("no pane %d", cmd.Target)
	}
	return st.applyToPane(sess, w, p, cmd)
}

// applyToPane performs a pane command on pane p of window w.
func (st *state) applyToPane(sess *session, w *window, p *pane, cmd *api.Command) error {
	if w.ephemeral && (cmd.Op == api.OpSplit || cmd.Op == api.OpMove) {
		return errors.New("open a new window while sign-in is running")
	}
	id := layout.PaneID(p.id)
	cols, rows := sess.area()
	dir := directions[cmd.Args[api.ArgDir]]
	switch cmd.Op {
	case api.OpToggleIDE:
		if !w.compactIDE {
			return errors.New("window has no compact IDE controls")
		}
		var show *bool
		switch p.kind() {
		case api.PaneChat:
			show = &w.showChat
		case api.PaneTerminal:
			show = &w.showTerminal
		default:
			return errors.New("expected chat or terminal")
		}
		*show = !*show
		if *show {
			w.focused = p.id
		} else if viewer, ok := w.paneOfKind(api.PaneViewer); ok {
			w.focused = viewer
		}
		return nil
	case api.OpSplit:
		profile, folder := st.newPaneArgs(sess, cmd, p.id)
		return st.splitPane(sess, w, p.id, dir, cmd.Args[api.ArgKind], profile, folder)
	case api.OpClose:
		st.removePane(sess, w, p.id)
		return nil
	case api.OpResize:
		cells := cmd.Cells()
		if shown := w.visibleTree(); shown != w.tree {
			if _, err := layout.Neighbor(shown, id, dir, cols, rows); errors.Is(err, layout.ErrNoNeighbor) {
				dir = opposite[dir]
				if _, err := layout.Neighbor(shown, id, dir, cols, rows); errors.Is(err, layout.ErrNoNeighbor) {
					return nil
				}
				cells = -cells
			}
		}
		err := w.tree.ResizeCells(id, dir, cells, cols, rows)
		if errors.Is(err, layout.ErrNoEdge) {
			// At the window border, move the other edge the same way, as
			// tmux does: Ctrl+Left shrinks a pane on the left.
			err = w.tree.ResizeCells(id, opposite[dir], -cells, cols, rows)
		}
		if errors.Is(err, layout.ErrNoEdge) {
			return nil // a lone pane has no edge to move
		}
		return err
	case api.OpZoom:
		if w.tree.Zoomed == id {
			w.tree.Unzoom()
			return nil
		}
		w.focused = p.id
		return w.tree.Zoom(id)
	case api.OpSwap:
		if named := cmd.With(); named > 0 {
			return w.tree.Swap(id, layout.PaneID(named))
		}
		other, err := layout.Neighbor(w.visibleTree(), id, dir, cols, rows)
		if err != nil {
			return err
		}
		return w.tree.Swap(id, other)
	case api.OpMove:
		if named := cmd.With(); named > 0 {
			return w.tree.MoveWithin(id, layout.PaneID(named), dir, cols, rows)
		}
		return w.tree.MoveToEdgeWithin(id, dir, cols, rows)
	case api.OpFocus:
		target := id
		if _, ok := cmd.Args[api.ArgDir]; ok {
			// Leaving a zoomed pane unzooms, as tmux does, so the focused
			// pane is always on screen.
			w.tree.Unzoom()
			n, err := layout.Neighbor(w.visibleTree(), id, dir, cols, rows)
			if errors.Is(err, layout.ErrNoNeighbor) {
				return nil
			}
			if err != nil {
				return err
			}
			target = n
		}
		if w.tree.Zoomed != 0 && w.tree.Zoomed != target {
			w.tree.Unzoom()
		}
		w.focused = int(target)
		sess.active = w.index
		return nil
	case api.OpEven:
		return w.tree.Even(id)
	case api.OpOpen:
		return st.openKind(sess, w, p, cmd)
	}
	return fmt.Errorf("%w: %s is not a pane command", api.ErrInvalidCommand, cmd.Op)
}

// newPaneArgs returns the profile and folder for a new pane: the command's
// arguments, or else those of pane from (the shown window's focused pane
// when from is 0).
func (st *state) newPaneArgs(sess *session, cmd *api.Command, from int) (profile, folder string) {
	profile, folder = cmd.Args[api.ArgProfile], cmd.Args[api.ArgFolder]
	if from == 0 {
		if w := sess.shown(); w != nil {
			from = w.focused
		}
	}
	if _, p := sess.findPane(from); p != nil {
		if profile == "" {
			// A side pane has no profile of its own; a pane opened from it
			// runs where the side pane's folder is.
			profile = cmp.Or(p.profile, p.sideFrom)
		}
		if folder == "" {
			folder = p.folder()
		}
	}
	return profile, folder
}

// newWindowArgs returns the profile and folder for a new window. A terminal
// opened from an agent side pane uses that agent's host shell when available.
func (st *state) newWindowArgs(sess *session, cmd *api.Command) (profile, folder string) {
	profile, folder = st.newPaneArgs(sess, cmd, 0)
	if cmd.Args[api.ArgProfile] != "" || cmd.Args[api.ArgHostShell] == "true" ||
		(cmd.Args[api.ArgKind] != "" && cmd.Args[api.ArgKind] != api.PaneTerminal) {
		return profile, folder
	}
	w := sess.shown()
	if w == nil {
		return profile, folder
	}
	p := w.panes[w.focused]
	if p == nil || p.side == nil || st.srv.launch.isAgent == nil || !st.srv.launch.isAgent(p.sideFrom) || st.srv.launch.shell == nil {
		return profile, folder
	}
	if host, ok := st.srv.launch.shell(profile); ok {
		profile = host.Name
	}
	return profile, folder
}
