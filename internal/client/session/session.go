// Package session is the attached view: the panes of the shown window, their
// borders, and the status bar.
package session

import (
	"github.com/charmbracelet/colorprofile"
	"image/color"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/agentlaunch"
	"github.com/emmyfong/snow/internal/client/authpick"
	"github.com/emmyfong/snow/internal/client/clipboard"
	"github.com/emmyfong/snow/internal/client/copymode"
	"github.com/emmyfong/snow/internal/client/keys"
	"github.com/emmyfong/snow/internal/client/menu"
	"github.com/emmyfong/snow/internal/client/modelpick"
	"github.com/emmyfong/snow/internal/client/mouse"
	"github.com/emmyfong/snow/internal/client/newsession"
	"github.com/emmyfong/snow/internal/client/picker"
	"github.com/emmyfong/snow/internal/client/resumepick"
	"github.com/emmyfong/snow/internal/client/runtimepick"
	"github.com/emmyfong/snow/internal/client/sessionlist"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

// DetachMsg asks the client to detach from the session and show the home
// page.
type DetachMsg struct{}

// Model is the session screen. Send queues a message for the server; it must
// keep order.
type Model struct {
	saveBeforeClose          *pendingClose
	windowEnvironmentRequest string

	send                 func(api.Message)
	theme                theme.Theme           // base adapted to the terminal's colors
	base                 theme.Theme           // the theme from the config
	profile              *colorprofile.Profile // the terminal's colors, once known
	keys                 *keys.Table
	now                  func() time.Time
	layout               *api.Layout
	preset               string // layout to apply to the first window, when set
	newPreset            string // layout to apply to a window being created
	winCount             int    // window count before that window is created
	pendingRuntime       string // the connection to bind to the first chat of a new session
	pendingRuntimePane   int
	pendingShell         bool
	runtimeBinding       string
	runtimeBindFailed    bool
	runtimeBindingPane   int
	startupRuntimePane   int
	startupRuntimeID     string
	newWindowRuntimes    []api.RuntimeConnection
	pendingWindowRuntime string
	newWindowPending     bool
	windowRuntimeRequest string
	windowRuntimeSeq     uint64
	windowRuntimePending bool
	panes                map[int]*paneState
	profiles             api.ProfileList
	pendingAgentForm     *agentlaunch.Model
	pendingAgentTarget   int
	pendingAgentWindows  int
	kinds                []api.PaneKindInfo // what the server can open, for a picker
	sessions             []api.SessionInfo  // the server's last session list
	agents               []api.AgentInfo    // the server's last agent list
	messages             []api.AgentMessage // the server's last agent messages, oldest first
	chains               []api.AgentChain   // the server's last message exchanges
	cols, rows           int
	prefixed             bool    // the prefix key was pressed; the next key is a command
	prefixKey            tea.Key // the key that started the prefix, for send-prefix
	prefixSeq            int     // counts prefix presses, to match a hint timer to its press
	hint                 bool    // the which-key popup is showing
	hintDelay            time.Duration
	early                []api.Input // input typed before the first Layout named a pane
	message              string      // why the last request was refused
	messageAt            time.Time
	notice               string // a note on what the user did, such as a copy; not a refusal
	noticeAt             time.Time
	ticking              bool // the clock tick is running
	picker               *picker.Model
	switcher             *sessionlist.Model        // the session list, when open
	prompt               *prompting                // the command popup, when open
	confirm              *confirmation             // a question waiting for y or n
	rename               *renaming                 // the window name being typed
	menu                 *menu.Model               // the right-click menu
	move                 *moveDrag                 // a pane grip held by the pointer
	drag                 *mouse.Drag               // a border held by the pointer
	grab                 *grab                     // the pane a held button belongs to
	pending              api.Command               // the command the open picker completes
	copy                 *copymode.Model           // copy mode over a pane, when open
	setClip              func(text string) tea.Cmd // puts text on the system clipboard
	dragFrom             *paneDrag                 // a left press in a pane, until it moves or lets go
	ownPress             *ownClick                 // a left press in a pane the client draws, until it moves or lets go
	own                  map[int]ownPane           // pane ID → pane the client draws, such as a chat
	modelPick            *modelpick.Model          // the model picker, when open
	modelList            api.ModelList             // the server's last model list
	// runtimeModels is the last model list of each Claude Code chat pane.
	runtimeModels map[int]api.ModelList
	modelPane     int // the pane modelPick chooses a model for
	// gatewayEvery is how often an open picker asks again while a gateway
	// starts. Tests shorten it.
	gatewayEvery     time.Duration
	firstRun         map[int]bool      // panes the first-run flow ran for
	over             *overlay          // the mode picker, resume picker, or help, when open
	resume           *resumepick.Model // the resume picker, when over is it
	deleteChatSeq    uint64
	authPick         *authpick.Model // the login picker, when open
	runtimePick      *runtimepick.Model
	runtimePane      int
	runtimeSeq       uint64
	runtimeRequestID string
	runtimeAfter     string
	authPane         int          // the pane authPick serves
	authList         api.AuthList // the server's last provider key list
	authWait         map[int]bool // panes waiting for the first-run key list
	authAfter        map[int]bool // panes to open the model picker for after a login
	loginPane        int          // the pane whose login check runs, or 0
	loginWait        bool         // open the login picker when the first layout arrives
	logoutPane       int          // the pane whose /logout waits for a key list, or 0
	// ownTicking is set while a tick for animating panes is pending.
	ownTicking bool
	hideUsage  bool // chats leave out the context gauge and the cost

	paintedBackground color.Color
}

// maxEarly bounds input held before the first Layout. The Layout follows
// Attach at once, so only a fast typist or a paste can fill it.
const maxEarly = 256

// messageFor is how long a refused request's message stays in the status
// bar.
const messageFor = 3 * time.Second

// clockEvery is how often the status bar's clock is redrawn.
const clockEvery = 15 * time.Second

type clearMessageMsg struct{ at time.Time }

type clearNoticeMsg struct{ at time.Time }

type clockMsg struct{}

// New returns a session screen that sends input through send.
func New(send func(api.Message), opts ...Option) *Model {
	m := &Model{send: send, theme: theme.Default(), base: theme.Default(), keys: keys.Default(), hintDelay: hintDelay, gatewayEvery: gatewayCheckEvery, now: time.Now,
		panes: map[int]*paneState{}, own: map[int]ownPane{}, firstRun: map[int]bool{}, authWait: map[int]bool{},
		authAfter: map[int]bool{}, setClip: clipboard.Set}
	m.send = func(msg api.Message) {
		var include func(int, string) bool
		switch c := msg.(type) {
		case *api.SidePaneAction:
			if c.Action == api.ViewerActCloseTab && c.Args["discard"] != "true" {
				include = func(id int, path string) bool { return id == c.Pane && path == c.Args[api.ArgPath] }
			}
		case *api.Command:
			switch c.Op {
			case api.OpClose:
				include = func(id int, _ string) bool { return c.Target == id }
			case api.OpCloseWindow:
				include = func(id int, _ string) bool {
					if m.layout != nil {
						for _, w := range m.layout.Windows {
							if w.Index == c.Target {
								for _, p := range w.Panes {
									if p.ID == id {
										return true
									}
								}
							}
						}
					}
					return false
				}
			}
		}
		if include != nil && m.askUnsaved(m.dirtyFiles(include), func() { send(msg) }) {
			return
		}
		send(msg)
	}
	for _, o := range opts {
		o(m)
	}
	return m
}

// SetSize sets the screen size in cells.
func (m *Model) SetSize(cols, rows int) {
	m.cols, m.rows = cols, rows
	m.syncMove()
	if m.over == nil {
		return
	}
	if dialog, ok := m.over.popup.(*newsession.Model); ok {
		dialog.SetSize(cols, m.windowRows())
		if box, _, _ := dialog.View(m.theme, cols, m.windowRows()); box == "" {
			m.over = nil
		}
	}
}

// Update applies server messages and handles keys.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if m.move != nil {
		// A server reply can open a popup between a press and a release.
		defer func() {
			if m.modal() {
				m.move = nil
			}
		}()
	}
	switch msg := msg.(type) {
	case *api.Layout:
		m.applyLayout(msg)
		if m.pendingAgentForm != nil && len(msg.Windows) > m.pendingAgentWindows {
			m.pendingAgentForm, m.pendingAgentTarget, m.pendingAgentWindows = nil, 0, 0
		}
		m.finishShellStartup()
		m.applyPendingLayout()
		m.applyPendingWindowLayout(msg)
		login := m.openWaitingLogin()
		if !m.ticking {
			m.ticking = true
			return tea.Batch(login, tick())
		}
		return login
	case *api.PaneUpdate:
		m.applyUpdate(msg)
	case *api.ChatSnapshot, *api.ChatEvent, *api.FileList, *api.FileText, *api.FileSaved, *api.SidePaneState, ownTickMsg:
		return m.ownMsg(msg)
	case tea.ColorProfileMsg:
		// The terminal's color depth is known only now; text that would
		// vanish when colors are reduced switches to black or white.
		m.profile = &msg.Profile
		m.SetTheme(m.base)
	case *api.ProfileList:
		m.profiles = *msg
	case *api.PaneKinds:
		m.kinds = msg.Kinds
	case *api.ModelList:
		return m.setModelList(msg)
	case gatewayCheckMsg:
		return m.checkGateways()
	case *api.ConversationList:
		m.setConversationList(msg)
		if p := m.own[msg.Pane]; p != nil {
			p.Feed(msg)
			m.sendListRequest(msg.Pane)
		}
	case *api.ConversationDeleted:
		m.refreshConversations()
	case *api.AuthList:
		return m.setAuthList(msg)
	case *api.EnvironmentList:
		if msg.RequestID == m.windowEnvironmentRequest && m.windowEnvironmentRequest != "" && m.over != nil {
			if pick, ok := m.over.popup.(*newsession.Model); ok {
				m.windowEnvironmentRequest = ""
				pick.SetEnvironments(msg.Options, msg.Selected)
				m.requestWindowRuntimes(pick)
			}
		}
	case *api.FolderCompletion:
		if m.over != nil {
			if pick, ok := m.over.popup.(*newsession.Model); ok {
				pick.SetFolderCompletion(msg)
			}
		}
	case windowEnvironmentTimeoutMsg:
		if msg.id == m.windowEnvironmentRequest && m.windowEnvironmentRequest != "" && m.over != nil {
			if pick, ok := m.over.popup.(*newsession.Model); ok {
				m.windowEnvironmentRequest = ""
				pick.SetEnvironmentNoAnswer()
			}
		}
	case *api.RuntimeConnections:
		if msg.Pane == 0 && msg.Agent == api.AgentClaude && msg.RequestID == m.windowRuntimeRequest {
			m.windowRuntimePending = false
			m.newWindowRuntimes = append([]api.RuntimeConnection(nil), msg.Connections...)
			if m.over != nil {
				if pick, ok := m.over.popup.(*newsession.Model); ok {
					pick.SetRuntimes(m.newWindowRuntimes)
				}
			}
			return nil
		}
		return m.runtimeConnections(msg)
	case *api.Login:
		return m.loginDone(msg)
	case *api.Logout:
		return m.logoutDone(msg)
	case *api.AgentList:
		m.setAgents(msg)
	case *api.SessionList:
		m.sessions = msg.Sessions
		if m.switcher != nil {
			m.switcher.SetSessions(msg.Sessions)
		}
	case *api.Scrollback:
		return m.copyReceive(msg)
	case *api.SearchResult:
		return m.copyReceive(msg)
	case clipboard.ErrMsg:
		// A failed copy must not leave the success it announced behind.
		m.notice = ""
		return m.ShowError(msg.Error())
	case *api.Error:
		if msg.Code == api.CodeNotice {
			return m.showNotice(msg.Message)
		}
		if form := m.pendingAgentForm; form != nil {
			target := m.pendingAgentTarget
			m.pendingAgentForm, m.pendingAgentTarget, m.pendingAgentWindows = nil, 0, 0
			switch msg.Code {
			case api.CodeBranchExists, api.CodeBadBranch, api.CodeFolderBusy:
				if m.over != nil {
					return m.ShowError(msg.Message)
				}
				form.Refused(msg.Code, msg.Message)
				return m.showAgentLaunch(form, target)
			}
		}
		if m.windowRuntimePending && msg.Code == api.CodeBadCommand && msg.Message == api.ErrInvalidRuntime.Error() {
			m.windowRuntimePending = false
			return nil
		}
		if m.newWindowPending {
			m.newWindowPending, m.newPreset, m.pendingWindowRuntime = false, "", ""
		}
		if m.pendingShell {
			m.pendingShell = false
			m.early = nil
			return m.ShowError(msg.Message)
		}
		if m.startupRuntimeID != "" && msg.Code == api.CodeBadCommand && msg.Message == api.ErrInvalidRuntime.Error() {
			m.runtimeBindingPane = m.startupRuntimePane
			m.startupRuntimeID, m.startupRuntimePane = "", 0
			m.runtimeAfter, m.runtimeBinding, m.runtimeBindFailed = "", "", true
			return m.ShowError(msg.Message)
		}
		if cmd, ok := m.authError(msg.Message); ok {
			return cmd
		}
		return m.ShowError(msg.Message)
	case clearMessageMsg:
		if msg.at.Equal(m.messageAt) {
			m.message = ""
		}
	case clearNoticeMsg:
		if msg.at.Equal(m.noticeAt) {
			m.notice = ""
		}
	case hintMsg:
		m.showHint(msg)
	case clockMsg:
		return tick()
	case tea.KeyPressMsg:
		return m.key(msg.Key())
	case tea.MouseMsg:
		return m.mouseMsg(msg)
	case tea.PasteMsg:
		switch c := m.focusedOwn(); {
		case m.authPick != nil:
			m.authPick.Paste(msg.Content)
		case m.over != nil:
			if m.over.paste != nil {
				m.over.paste(msg.Content)
			}
		case m.modelPick != nil, m.picker != nil, m.switcher != nil:
		case m.prompt != nil:
			m.setPromptInput(m.prompt.input + ui.PasteLine(msg.Content))
		case m.copy != nil, m.confirm != nil:
		case m.rename != nil:
			m.renamePaste(msg.Content)
		case m.modal():
		case m.shellStartupPending():
			m.queueEarly(api.Input{Paste: msg.Content})
		case m.startupInputBlocked(m.focusedPaneID()):
			return nil
		case c != nil:
			c.Paste(msg.Content)
			m.sendFileRequest(m.focusedPaneID())
			if v, ok := c.(viewerPane); ok {
				if update := v.DirtyUpdate(v.CurrentPath()); update != nil {
					m.send(update)
				}
			}
		default:
			m.input(api.Input{Paste: msg.Content})
		}
	}
	return nil
}

// SetPendingLayout arranges the first window after a newly created session
// reports its first pane.
func (m *Model) SetPendingLayout(name string) { m.preset = name }

// SetPendingRuntime binds connection to the first chat after a new session
// attaches.
func (m *Model) SetPendingRuntime(connection string) {
	m.pendingRuntime = connection
	m.early = nil
}

// SetPendingShell buffers input until the new session's first shell arrives.
func (m *Model) SetPendingShell() {
	m.pendingShell = true
}

func (m *Model) applyPendingLayout() {
	if m.preset == "" || m.pendingShell {
		return
	}
	w := m.shown()
	if w == nil || len(w.Panes) == 0 {
		return
	}
	name := m.preset
	m.preset = ""
	m.send(&api.Command{Op: api.OpLayout, Target: w.Panes[0].ID, Args: map[string]string{api.ArgName: name}})
}

// ShowError shows text in the status bar for a moment: why a request was
// refused, or why something the user asked for cannot happen.
func (m *Model) ShowError(text string) tea.Cmd {
	m.message, m.messageAt = text, m.now()
	at := m.messageAt
	return tea.Tick(messageFor, func(time.Time) tea.Msg { return clearMessageMsg{at} })
}

// showNotice shows text in the status bar for a moment: something that
// worked, such as a saved key.
func (m *Model) showNotice(text string) tea.Cmd {
	m.notice, m.noticeAt = text, m.now()
	at := m.noticeAt
	return tea.Tick(messageFor, func(time.Time) tea.Msg { return clearNoticeMsg{at} })
}

func tick() tea.Cmd {
	return tea.Tick(clockEvery, func(time.Time) tea.Msg { return clockMsg{} })
}

// shown returns the window on screen, or nil before the first Layout.
func (m *Model) shown() *api.WindowInfo {
	if m.layout == nil {
		return nil
	}
	for i := range m.layout.Windows {
		if m.layout.Windows[i].Index == m.layout.Active {
			return &m.layout.Windows[i]
		}
	}
	return nil
}

// focused returns the focused pane of the shown window, or nil. A layout
// that marks no pane focused, as from a server before #53, focuses the
// first pane.
func (m *Model) focused() *api.PaneInfo {
	w := m.shown()
	if w == nil || len(w.Panes) == 0 {
		return nil
	}
	for i := range w.Panes {
		if w.Panes[i].Focused {
			return &w.Panes[i]
		}
	}
	return &w.Panes[0]
}

// input sends in to the focused pane. Before the first Layout there is no
// pane yet, so input waits; dropping it would lose what the user typed right
// after starting snow.
func (m *Model) input(in api.Input) {
	p := m.focused()
	if p == nil {
		m.queueEarly(in)
		return
	}
	in.Pane = p.ID
	m.send(&in)
}

func (m *Model) queueEarly(in api.Input) {
	if len(m.early) < maxEarly {
		m.early = append(m.early, in)
	}
}

func (m *Model) applyLayout(l *api.Layout) {
	m.layout = l
	defer m.syncCopy()
	defer m.syncDrag()
	defer m.syncPanes()
	present := map[int]bool{}
	zoomed := false
	for _, w := range l.Windows {
		zoomed = zoomed || w.Zoomed
		if w.IDEChat != 0 {
			present[w.IDEChat] = true
		}
		for _, p := range w.Panes {
			present[p.ID] = true
			st, ok := m.panes[p.ID]
			if !ok {
				st = &paneState{}
				m.panes[p.ID] = st
			}
			st.lines = resize(st.lines, p.Rect.H)
		}
	}
	for id := range m.panes {
		if !present[id] {
			delete(m.panes, id)
		}
	}
	if !zoomed && (m.runtimeBinding != "" || m.runtimeBindFailed) && !present[m.runtimeBindingPane] {
		m.runtimeBinding, m.runtimeBindFailed, m.runtimeBindingPane = "", false, 0
		m.startupRuntimeID, m.startupRuntimePane = "", 0
	}
	if m.pendingRuntime != "" {
		m.early = nil
	} else if !m.pendingShell {
		m.flushEarly()
	}
}

// modal reports whether a popup or a question holds the keyboard.
func (m *Model) modal() bool {
	return m.picker != nil || m.switcher != nil || m.modelPick != nil || m.authPick != nil || m.over != nil || m.prompt != nil || m.confirm != nil || m.rename != nil || m.menu != nil || m.copy != nil
}
