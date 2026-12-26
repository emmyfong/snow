package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/layout"
	"github.com/emmyfong/snow/internal/store"
	"github.com/emmyfong/snow/internal/worktree"
	"github.com/emmyfong/snow/pkg/api"
)

// canonicalizeSavedWorktrees replaces saved aliases with the paths Git lists.
// It runs before restore reaches the model goroutine, which must not wait for Git.
func (s *Server) canonicalizeSavedWorktrees(snap *store.Snapshot) error {
	if snap == nil {
		return nil
	}
	for wi := range snap.Windows {
		for pi := range snap.Windows[wi].Panes {
			pane := &snap.Windows[wi].Panes[pi]
			if pane.Worktree == "" {
				continue
			}
			distro, _ := s.distroOf(pane.Profile)
			ctx, cancel := context.WithTimeout(context.Background(), gitWait)
			repo := worktree.Repo{Path: pane.Worktree, Distro: distro}
			path, err := repo.CanonicalPath(ctx, pane.Worktree)
			cancel()
			if err != nil {
				s.log.Warn("list saved agent worktree", "worktree", pane.Worktree, "err", err)
				return fmt.Errorf("restore agent worktree %s: %w", pane.Worktree, err)
			}
			pane.Worktree = path
		}
	}
	return nil
}

// loadSaved reads the snapshot of session when it is saved and not
// running, for an attach to restore. It reads the file outside the model
// goroutine, which must never wait for disk. It returns nil when there is
// nothing to restore.
func (s *Server) loadSaved(session string) (*store.Snapshot, error) {
	if s.store == nil {
		return nil, nil
	}
	saved := false
	s.call(func(st *state) {
		_, running := st.sessions[session]
		_, saved = st.saved[session]
		saved = saved && !running
	})
	if !saved {
		return nil, nil
	}
	snap, err := s.store.Load(session)
	if _, broken := errors.AsType[*store.DecodeError](err); broken {
		// The file broke after start-up: set it aside, as at start-up.
		note := s.setAside(err)
		s.call(func(st *state) {
			delete(st.saved, session)
			st.notes = append(st.notes, note)
			st.sessionsChanged()
		})
		return nil, errors.New(note)
	}
	if errors.Is(err, fs.ErrNotExist) {
		// Deleted outside Snow: forget it, and the attach finds no session.
		s.call(func(st *state) {
			delete(st.saved, session)
			st.sessionsChanged()
		})
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &snap, nil
}

// restore rebuilds snap as a running session of cols by rows cells: its
// windows with their numbers, names, layouts, and focus, and each pane
// running its profile in its folder below its saved lines. Panes get new
// IDs. A profile that no longer exists runs the default; a folder that is
// gone falls back as for any new pane. A chat pane takes its conversation
// from chats, which resumeChats made off this goroutine, and an agent its
// role from roles, which restoreRoles made there too.
func (st *state) restore(snap *store.Snapshot, chats map[int]*restoredChat, roles map[int]restoredRole, cols, rows int) (*session, error) {
	sess := &session{name: snap.Name, lastUsed: time.Now(), cols: cols, rows: rows}
	for i := len(snap.Chats) - 1; i >= 0; i-- {
		sess.noteChat(snap.Chats[i])
	}
	for _, id := range sess.chats {
		sess.chatOpened[id] = snap.Saved
	}
	for _, sw := range snap.Windows {
		w, err := st.restoreWindow(sess, sw, snap.Saved, chats, roles)
		if err != nil {
			st.closeSession(sess)
			return nil, fmt.Errorf("restore %s: %w", snap.Name, err)
		}
		sess.windows = append(sess.windows, w)
	}
	if len(sess.windows) == 0 {
		if _, err := st.newWindow(sess, st.firstKind(), "", ""); err != nil {
			return nil, fmt.Errorf("restore %s: %w", snap.Name, err)
		}
	}
	slices.SortFunc(sess.windows, func(a, b *window) int { return a.index - b.index })
	sess.active = sess.windows[0].index
	if sess.window(snap.Active) != nil {
		sess.active = snap.Active
	}
	return sess, nil
}

// restoreWindow starts the panes of sw in a tree with new pane IDs.
func (st *state) restoreWindow(sess *session, sw store.Window, savedAt time.Time, chats map[int]*restoredChat, roles map[int]restoredRole) (*window, error) {
	saved := map[int]store.Pane{}
	for _, p := range sw.Panes {
		saved[p.ID] = p
	}
	tree := &layout.Tree{}
	if err := json.Unmarshal(sw.Layout, tree); err != nil || tree.Root == nil {
		st.srv.log.Warn("saved layout unusable; restoring its first pane alone", "session", sess.name, "window", sw.Index, "err", err)
		first := 0
		if len(sw.Panes) > 0 {
			first = sw.Panes[0].ID
		}
		tree = layout.New(layout.PaneID(first))
	}
	ids := map[layout.PaneID]layout.PaneID{}  // old ID → new
	olds := map[layout.PaneID]layout.PaneID{} // new ID → old
	renumber(tree.Root, func(old layout.PaneID) layout.PaneID {
		id := layout.PaneID(st.nextPane)
		st.nextPane++
		ids[old], olds[id] = id, old
		return id
	})
	tree.Zoomed = ids[tree.Zoomed]
	w := &window{compactIDE: sw.CompactIDE, showTerminal: sw.ShowTerminal, showChat: sw.ShowChat, index: sw.Index, name: sw.Name, tree: tree, panes: map[int]*pane{}, focused: int(ids[layout.PaneID(sw.Focused)])}
	if sess.window(w.index) != nil {
		w.index = sess.freeIndex()
	}
	cols, rows := sess.area()
	rects := unzoomedRects(tree, cols, rows)
	// Start panes in layout order, so a failure part way is reproducible.
	for _, id := range tree.Panes() {
		sp := saved[int(olds[id])]
		r := rects[id]
		var p *pane
		var err error
		_, side := st.srv.kinds.side[sp.Kind]
		if rc := chats[sp.ID]; sp.Kind == store.KindChat && rc != nil && rc.conv != nil {
			p = rc.paneFor(int(id), sp.Profile)
		} else if side {
			p, err = st.srv.openSide(st, int(id), sp.Kind, sp.Profile, sp.Folder, sp.Conversation, 0)
			if err == nil {
				if v, ok := p.side.(*viewerPane); ok {
					err = v.restoreTabs(sp.Viewer)
					if err != nil {
						st.closePane(p)
					}
				}
			}
		} else {
			divider := checkpointDivider(savedAt, r.W)
			role, hasRole := roles[sp.ID]
			p, err = st.srv.startPaneArgs(int(id), r.W, r.H, sp.Profile, sp.Folder, preamble(sp.Scrollback, divider), role.args)
			if errors.Is(err, ErrUnknownProfile) {
				// The default profile is no agent: the role's options would
				// reach a shell.
				hasRole = false
				p, err = st.srv.startPane(int(id), r.W, r.H, "", sp.Folder, preamble(sp.Scrollback, divider))
			}
			if err == nil {
				p.worktree, p.branch = sp.Worktree, sp.Branch
				if hasRole {
					info := role.info.info()
					p.role = &info
				}
			}
		}
		if err != nil {
			for _, started := range w.panes {
				st.closePane(started)
			}
			return nil, err
		}
		w.panes[int(id)] = p
		if p.chat != nil {
			id := p.chat.savedID()
			if slices.Contains(sess.chats, id) {
				sess.chatOpened[id] = time.Now()
			} else {
				sess.noteChat(id)
			}
			// A fallback pane keeps the old saved reference until its first
			// message. Its new conversation still belongs to the session.
			if current := p.chat.snap.Conversation; current != id {
				sess.noteChat(current)
			}
		}
	}
	if w.panes[w.focused] == nil {
		w.focused = int(tree.Panes()[0])
	}
	if w.name == "" {
		w.name = w.panes[w.focused].name()
	}
	return w, nil
}

// renumber gives every leaf under n the ID next returns for its old one.
func renumber(n *layout.Node, next func(layout.PaneID) layout.PaneID) {
	if len(n.Children) == 0 {
		n.Pane = next(n.Pane)
		return
	}
	for _, c := range n.Children {
		renumber(c, next)
	}
}

// closeSession closes every pane of a session that never started fully.
func (st *state) closeSession(sess *session) {
	for _, w := range sess.windows {
		for _, p := range w.panes {
			st.closePane(p)
		}
	}
}

const restoredDividerPrefix = "─── restored from "

// restoredDivider is the line shown under a pane's saved lines.
func restoredDivider(saved time.Time) string {
	when := "an earlier session"
	if !saved.IsZero() {
		when = saved.Local().Format("Jan 2 15:04")
	}
	// Keep the marker on one row so the next snapshot can discard it.
	return dividerLine(restoredDividerPrefix + when + " ───")
}

const checkpointPrefix = "─── saved"
const compactGapMarker = "─── gap?"

func checkpointDivider(saved time.Time, width int) string {
	if width < ansi.StringWidth(compactGapMarker) {
		return ""
	}
	text := checkpointPrefix + " output · later output may be missing"
	if ansi.StringWidth(text) > width {
		text = checkpointPrefix + " · possible gap"
	}
	if ansi.StringWidth(text) > width {
		return dividerLine(compactGapMarker)
	}
	if !saved.IsZero() {
		dated := text + " · " + saved.Local().Format("Jan 2 15:04")
		if ansi.StringWidth(dated) <= width {
			text = dated
		}
	}
	return dividerLine(text)
}

func dividerLine(text string) string {
	return "\x1b[?7l\x1b[2m" + text + "\x1b[0m\x1b[?7h"
}

// isRestoredDivider matches the divider with styles and right padding removed.
// A pane too narrow to retain the whole prefix cannot match.
func isRestoredDivider(line string) bool {
	plain := strings.TrimRight(ansi.Strip(line), " ")
	return plain == compactGapMarker || strings.HasPrefix(plain, restoredDividerPrefix) || strings.HasPrefix(plain, checkpointPrefix+" output · ") || strings.HasPrefix(plain, checkpointPrefix+" · ")
}

// preamble is what a restored pane shows before its program starts: the
// saved lines, each with its styles reset, then the divider.
func preamble(lines []string, divider string) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l)
		b.WriteString("\x1b[0m\r\n")
	}
	if divider != "" {
		b.WriteString(divider)
		b.WriteString("\r\n")
	}
	return b.String()
}

// savedList lists the saved sessions that are not running, for the home
// page.
func (st *state) savedList() []api.SessionInfo {
	var out []api.SessionInfo
	for name, info := range st.saved {
		if _, running := st.sessions[name]; running {
			continue
		}
		out = append(out, api.SessionInfo{Name: name, Windows: info.Windows, State: api.StateSaved, LastUsed: info.Saved})
	}
	return out
}

// unzoomedRects lays out every pane of tree as if no pane were zoomed. A
// zoomed window shows one pane, but the hidden ones still start at their
// real size: a pane started at 1x1 would wrap its restored lines to one
// cell each, and a resize does not join them again.
func unzoomedRects(tree *layout.Tree, cols, rows int) map[layout.PaneID]layout.Rect {
	return layout.Rects(&layout.Tree{Root: tree.Root}, cols, rows).Panes
}
