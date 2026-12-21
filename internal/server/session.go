package server

import (
	"cmp"
	"fmt"
	pathpkg "path"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/emmyfong/snow/internal/layout"
	"github.com/emmyfong/snow/internal/store"
	"github.com/emmyfong/snow/pkg/api"
)

const defaultCols, defaultRows = 80, 24

// state is everything the model goroutine owns.
type state struct {
	srv         *Server
	sessions    map[string]*session
	clients     map[*client]struct{}
	nextPane    int
	served      bool                   // a session or a client has existed; once neither is left, Done closes
	savedAt     map[string]uint64      // session → contentVersion at its last save
	saved       map[string]store.Info  // sessions with a saved file, running or not
	notes       []string               // notes on saved files that could not be read
	saveProblem string                 // why saving fails, or "" while it works
	endTimers   map[string]*time.Timer // sessions that ended, waiting to be deleted
	// defaultModel and defaultEffort go to every new chat. Empty Model
	// means the client asks the user to choose before the first message.
	defaultModel, defaultEffort string
	models                      modelCache      // provider model lists for the picker
	hint                        string          // the hint the clients last heard
	agentsSent                  []api.AgentInfo // the agent list the clients last heard
	// messages and chains are the durable agent messages the service owns;
	// they arrive by a non-blocking post, never by a read of its store.
	messages, messagesSent []api.AgentMessage
	chains, chainsSent     []api.AgentChain
	messagesSeq            uint64 // the number of the log last taken
	// prestarted is offered to the chat pane that the running attach or
	// command opens. It is set only for the length of that call.
	prestarted *prestarted
	// remembered is the project layout last saved for each chat folder,
	// so an unchanged layout is not written again.
	remembered map[string]string
	// marks are the commits Snow saw agents make, for the git pane.
	marks         commitMarks
	runtimeAuth   map[string]bool // connection authentication operation in progress
	runtimeLogins map[string]*runtimeLogin
	runtimeReady  map[string]bool // a runtime started since the last sign-in change
	// runtimeSignIn is the last sign-in check per Claude Code connection.
	runtimeSignIn map[string]signInCheck
	// runtimeChecking says a background sign-in check runs for a connection.
	runtimeChecking map[string]bool
	// runtimeSignInGen counts sign-in changes, so a stale check is dropped.
	runtimeSignInGen map[string]uint64
	// runtimeModels holds the models each connection's Claude Code reported.
	runtimeModels map[string][]api.ModelInfo
}

// worktreeInUse reports whether a live pane owns path.
func (st *state) worktreeInUse(path string) bool {
	for _, sess := range st.sessions {
		for _, w := range sess.windows {
			for _, p := range w.panes {
				if p.worktree != "" && sameWorktreePath(p.worktree, path) {
					return true
				}
			}
		}
	}
	return false
}

func sameWorktreePath(a, b string) bool {
	a = pathpkg.Clean(strings.ReplaceAll(a, `\`, "/"))
	b = pathpkg.Clean(strings.ReplaceAll(b, `\`, "/"))
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

type session struct {
	name       string
	windows    []*window // ordered by index
	active     int       // index of the shown window
	lastUsed   time.Time
	chats      []string // saved chat IDs, newest opened first
	chatOpened map[string]time.Time
	cols, rows int
	// needsYou is the count of waiting agents the clients last heard of.
	needsYou int
}

func newState(s *Server) *state {
	st := &state{srv: s, sessions: map[string]*session{}, clients: map[*client]struct{}{}, nextPane: 1, savedAt: map[string]uint64{}, saved: s.savedInfos(), notes: s.startNotes, endTimers: map[string]*time.Timer{}, models: newModelCache(), remembered: map[string]string{}}
	if s.opts.Chat != nil {
		st.defaultModel, st.defaultEffort = s.opts.Chat.DefaultModel, s.opts.Chat.DefaultEffort
	}
	if s.messages != nil {
		st.messages, st.chains = s.messages.current()
	}
	return st
}

// createSession starts a session with one window and one pane in dir: a
// chat when the server runs chats, else a shell, unless kind selects one.
// An empty name takes the lowest free number: "0", "1", ...
func (st *state) createSession(name string, cols, rows int, dir, kind, profile string) (*session, error) {
	if name == "" {
		name = st.freeNumber()
	}
	if _, ok := st.sessions[name]; ok {
		return nil, fmt.Errorf("%w: %s", ErrSessionExists, name)
	}
	if cols <= 0 || rows <= 0 {
		cols, rows = defaultCols, defaultRows
	}
	sess := &session{name: name, lastUsed: time.Now(), cols: cols, rows: rows}
	var project *layout.Template // taken with the prestarted chat
	if st.prestarted != nil {
		project = st.prestarted.project
	}
	if profile == "" && kind == api.PaneTerminal && st.srv.launch.shell != nil {
		host, ok := st.srv.launch.shell("")
		if !ok {
			return nil, fmt.Errorf("%w: shell for the default profile is unavailable", ErrUnknownProfile)
		}
		profile = host.Name
	}
	if kind == "" {
		kind = st.firstKind()
	}
	w, err := st.newWindow(sess, kind, profile, dir)
	if err != nil {
		return nil, fmt.Errorf("start pane for %s: %w", name, err)
	}
	if project != nil {
		st.restoreProject(sess, w, *project)
	}
	st.sessions[name] = sess
	st.served = true
	st.save(sess)
	st.srv.log.Info("session created", "session", name, "profile", w.name)
	return sess, nil
}

// firstKind is the kind of the first pane of a session: a chat when the
// server runs chats, else a shell.
func (st *state) firstKind() string {
	if st.srv.opts.Chat != nil {
		return api.PaneChat
	}
	return api.PaneTerminal
}

func (st *state) freeNumber() string {
	for i := 0; ; i++ {
		if _, ok := st.sessions[strconv.Itoa(i)]; !ok {
			return strconv.Itoa(i)
		}
	}
}

func (st *state) killSession(name string) error {
	sess, ok := st.sessions[name]
	if _, saved := st.saved[name]; !ok && saved {
		st.unsave(name)
		st.sessionsChanged()
		return nil
	}
	if !ok {
		return fmt.Errorf("%w: %s", ErrNoSession, name)
	}
	for _, w := range sess.windows {
		for _, p := range w.panes {
			st.closePane(p)
		}
	}
	st.endSession(sess)
	st.unsave(name) // killed on purpose: no wait
	return nil
}

// endSession forgets sess and closes Done when no session and no client is
// left. Its clients stay connected, detached, so they can show the home page.
func (st *state) endSession(sess *session) {
	delete(st.sessions, sess.name)
	st.unsaveLater(sess.name)
	for c := range st.clients {
		if c.session == sess.name {
			st.enqueue(c, &api.Error{Code: api.CodeSessionEnded, Message: "session " + sess.name + " ended"})
			unattach(c)
		}
	}
	st.srv.log.Info("session ended", "session", sess.name)
	st.sessionsChanged()
	st.maybeDone()
}

// paneExited removes the pane whose program exited, and its window and
// session when they become empty. A pane that ended because WSL stopped
// stays, waiting for r. A pane that a command already closed is gone, so its
// exit does nothing.
func (st *state) paneExited(id int, ended bool) {
	for _, sess := range st.sessions {
		w, p := sess.findPane(id)
		if p == nil {
			continue
		}
		if ended {
			st.endPane(sess, p)
			return
		}
		// The exit status explains a shell that exits at once, such as a
		// broken profile.
		st.srv.log.Info("pane exited", "session", sess.name, "pane", id, "err", p.term.Err())
		st.removePane(sess, w, id)
		if _, ok := st.sessions[sess.name]; ok {
			st.repaint(sess) // closing a pane unzooms its window
			st.changed(sess)
		}
		return
	}
}

func (st *state) sessionList() []api.SessionInfo {
	attached := map[string]int{}
	for c := range st.clients {
		if c.session != "" {
			attached[c.session]++
		}
	}
	out := st.savedList()
	for _, sess := range st.sessions {
		out = append(out, api.SessionInfo{
			Name:               sess.name,
			Windows:            len(sess.windows),
			Attached:           attached[sess.name],
			State:              api.StateRunning,
			LastUsed:           sess.lastUsed,
			NeedsYou:           needsYou(sess),
			RunningClaudeChats: runningClaudeChats(sess),
			Chats:              len(sess.chats),
		})
	}
	slices.SortFunc(out, func(a, b api.SessionInfo) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

func runningClaudeChats(sess *session) int {
	count := 0
	for _, w := range sess.windows {
		for _, p := range w.panes {
			if p.chat != nil && p.chat.snap.Runtime != nil && p.chat.snap.Runtime.Kind == "claude-code" && p.chat.snap.Running {
				count++
			}
		}
	}
	return count
}

// sessionsChanged sends the session list to every client: the home page
// and the session screen's list both show what runs now.
func (st *state) sessionsChanged() {
	list := st.listMessage()
	for c := range st.clients {
		st.enqueue(c, list)
	}
	st.syncAgents()
}

// homeSessionsChanged refreshes session counts for clients that need them to
// decide whether quitting Snow will stop a Claude run. Attached clients do
// not use this count, and should not receive extra traffic during a turn.
func (st *state) homeSessionsChanged() {
	list := st.listMessage()
	for c := range st.clients {
		if c.session == "" {
			st.enqueue(c, list)
		}
	}
}

// listMessage is the session list every client gets, and remembers the
// hint it carries, so syncHint sends it again only on a change.
func (st *state) listMessage() *api.SessionList {
	st.hint = st.hookHint()
	return &api.SessionList{Sessions: st.sessionList(), Notes: st.listNotes(), Hint: st.hint}
}

func (st *state) closeAll() {
	for c := range st.clients {
		st.dropClient(c)
	}
	for _, sess := range st.sessions {
		for _, w := range sess.windows {
			for _, p := range w.panes {
				// Close panes off the model goroutine. Server.Close waits for
				// them after this loop, so all closes start before it waits.
				st.closePane(p)
			}
		}
	}
	st.sessions = map[string]*session{}
}

// listNotes is what the home page shows under the sessions.
func (st *state) listNotes() []string {
	notes := slices.Clone(st.notes)
	if st.saveProblem != "" {
		notes = append(notes, st.saveProblem)
	}
	// A note holds file paths and errors; a control character in one would
	// reach the client's terminal as an escape sequence.
	for i, n := range notes {
		notes[i] = plain(n)
	}
	return notes
}

// plain replaces control characters, which would reach a client's terminal
// as escape sequences, with ?.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}
		return r
	}, s)
}
