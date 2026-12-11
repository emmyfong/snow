package server

import (
	"github.com/emmyfong/snow/internal/store"
	"time"

	"github.com/emmyfong/snow/internal/term"
	"github.com/emmyfong/snow/pkg/api"
)

// attach shows a session to c: a running one, a saved one restored from
// snap, or a new one when asked.
func (st *state) attach(c *client, m *api.Attach, snap *store.Snapshot, chats map[int]*restoredChat, roles map[int]restoredRole) {
	if err := m.Validate(); err != nil {
		st.enqueue(c, &api.Error{Code: api.CodeBadCommand, Message: err.Error()})
		return
	}
	sess, ok := st.sessions[m.Session]
	var notices []string // what a restore wants the user to know, shown after the layout
	// The snapshot was read outside this goroutine; a kill or rename since
	// then makes it stale.
	if _, saved := st.saved[m.Session]; !saved {
		snap = nil
	}
	if !ok && snap != nil {
		cols, rows := c.cols, c.rows
		if cols <= 0 || rows <= 0 {
			cols, rows = defaultCols, defaultRows
		}
		var err error
		if sess, err = st.restore(snap, chats, roles, cols, rows); err != nil {
			st.srv.log.Warn("restore failed", "session", m.Session, "err", err)
			st.enqueue(c, &api.Error{Code: api.CodeAttachFailed, Message: err.Error()})
			return
		}
		st.sessions[sess.name] = sess
		st.served = true
		st.save(sess)
		st.srv.log.Info("session restored", "session", sess.name)
		for _, rc := range chats {
			if rc.notice != "" && (rc.used || rc.conv == nil) {
				notices = append(notices, rc.notice)
			}
		}
		ok = true
	}
	if !ok && !m.Create {
		msg := "no session named " + m.Session
		if m.Session == "" {
			msg = "no session name given"
		}
		st.enqueue(c, &api.Error{Code: api.CodeNoSession, Message: msg})
		return
	}
	if !ok && m.Create && m.Session != "" {
		if err := api.ValidNewSessionName(m.Session); err != nil {
			st.enqueue(c, &api.Error{Code: api.CodeBadCommand, Message: err.Error()})
			return
		}
	}
	if !ok {
		profile := st.srv.attachProfile(m.Profile, m.Dir)
		if m.Profile != "" {
			distro, _ := st.srv.profileDistro(profile)
			if problem := folderProblem(m.Dir, distro); problem != "" {
				st.enqueue(c, &api.Error{Code: api.CodeAttachFailed, Message: problem})
				return
			}
		}
		var err error
		if sess, err = st.createSession(m.Session, c.cols, c.rows, m.Dir, m.FirstKind, profile); err != nil {
			st.srv.log.Warn("attach failed", "session", m.Session, "err", err)
			// The client runs as the same user, so the error's paths are
			// not secret, and they say what to fix.
			st.enqueue(c, &api.Error{Code: api.CodeAttachFailed, Message: err.Error()})
			return
		}
		if notice := st.srv.paneFolderNotice(profile, m.Dir); notice != "" {
			notices = append(notices, notice)
		}
	}
	st.focusOnAttach(sess, m.Pane)
	st.syncAgentsPane(sess)
	prev := c.session
	if c.session != sess.name {
		st.clearViewerMarks(c)
	}
	c.session = sess.name
	c.focused = false // until this client says where its terminal stands
	c.last = map[int][]string{}
	c.seen = map[int]uint64{}
	c.chatLive = map[int]bool{}
	c.sideRev = map[int]uint64{}
	sess.lastUsed = time.Now()
	st.enqueue(c, st.layout(sess))
	st.syncChats(c)
	for _, n := range notices {
		st.enqueue(c, &api.Error{Code: api.CodeNotice, Message: n})
	}
	st.enqueue(c, st.profileList())
	st.enqueue(c, &api.PaneKinds{Kinds: st.srv.kinds.kinds()})
	st.syncSides(c)
	st.fitSession(sess)
	st.sessionsChanged()
	if old, ok := st.sessions[prev]; ok && prev != sess.name {
		st.fitSession(old) // the session c left may grow back
	}
}

// resize records c's terminal size and refits its session. An invalid size
// is answered with an error and changes nothing.
func (st *state) resize(c *client, m *api.Resize) {
	if err := m.Validate(); err != nil {
		st.enqueue(c, &api.Error{Code: api.CodeBadSize, Message: err.Error()})
		return
	}
	c.cols, c.rows = m.Cols, m.Rows
	if sess, ok := st.sessions[c.session]; ok {
		st.fitSession(sess)
	}
}

// input sends a key or paste to a pane of c's session. The model goroutine
// only finds the pane; the write happens here, so a busy program cannot stall
// the model goroutine.
func (s *Server) input(c *client, in *api.Input) {
	if err := in.Validate(); err != nil {
		s.log.Info("ignored input", "err", err)
		return
	}
	var tp *term.Pane
	s.call(func(st *state) {
		if st.endedKey(c, in.Pane, in.Key) {
			return
		}
		if p := st.paneOf(c, in.Pane); p != nil {
			tp = p.term // nil for a chat pane: its keys go in ChatInput
			st.userTyped(st.sessions[c.session], p)
		}
	})
	if tp == nil {
		return
	}
	if in.Key != nil {
		tp.SendKey(toTermKey(*in.Key))
		return
	}
	tp.Paste(in.Paste)
}

var mouseButtons = map[string]term.Button{
	api.ButtonNone: term.ButtonNone, api.ButtonLeft: term.ButtonLeft, api.ButtonMiddle: term.ButtonMiddle,
	api.ButtonRight: term.ButtonRight, api.ButtonWheelUp: term.ButtonWheelUp, api.ButtonWheelDown: term.ButtonWheelDown,
}

var mouseActions = map[string]term.Action{
	api.ActionPress: term.ActionPress, api.ActionRelease: term.ActionRelease, api.ActionMotion: term.ActionMotion,
}

// mouse sends a mouse event to a pane of c's session. Like input, it only
// finds the pane on the model goroutine. The pane itself drops the event
// when its program did not ask for the mouse.
func (s *Server) mouse(c *client, m *api.Mouse) {
	if err := m.Validate(); err != nil {
		s.log.Info("ignored mouse event", "err", err)
		return
	}
	var tp *term.Pane
	s.call(func(st *state) {
		if p := st.paneOf(c, m.Pane); p != nil {
			tp = p.term
		}
	})
	if tp == nil { // no pane, or a chat pane
		return
	}
	tp.SendMouse(term.Mouse{X: m.X, Y: m.Y, Button: mouseButtons[m.Button], Action: mouseActions[m.Action]})
}

// paneOf returns the pane with id in c's attached session, or nil. A client
// never reaches panes of other sessions.
func (st *state) paneOf(c *client, id int) *pane {
	sess, ok := st.sessions[c.session]
	if !ok || c.dropped {
		return nil
	}
	_, p := sess.findPane(id)
	return p
}

// profileList names the profiles new panes can run.
func (st *state) profileList() *api.ProfileList {
	names := st.srv.launch.profiles()
	l := &api.ProfileList{Profiles: names}
	if len(names) > 0 {
		l.Default = names[0]
	}
	for _, n := range names {
		if st.srv.launch.isAgent(n) {
			l.Agents = append(l.Agents, n)
		}
	}
	for _, r := range st.srv.opts.Roles {
		l.Roles = append(l.Roles, r.info())
	}
	return l
}
