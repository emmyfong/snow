package client

import (
	"errors"
	"image/color"
	"time"

	"github.com/emmyfong/snow/internal/client/command"
	"github.com/emmyfong/snow/internal/client/confirm"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/home"
	"github.com/emmyfong/snow/internal/client/keys"
	"github.com/emmyfong/snow/internal/client/newsession"
	"github.com/emmyfong/snow/internal/client/session"
	"github.com/emmyfong/snow/internal/client/settings"
	"github.com/emmyfong/snow/internal/client/settings/panegroup"
	"github.com/emmyfong/snow/internal/client/settings/themegroup"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/internal/config"
	"github.com/emmyfong/snow/pkg/api"
)

// Result says how a client run ended.
type Result struct {
	Session  string // the attached session's name
	Detached bool   // the user detached; the session keeps running
	Running  int    // sessions that run when the client quits
	Restart  bool   // the user asked cmd/snow to restart the server
	Err      error  // a refused request (*api.Error) or ErrConnectionLost
}

// ErrConnectionLost reports that the connection closed without the server
// saying why: the server crashed or was killed, or dropped this client.
var ErrConnectionLost = errors.New("lost connection to the server")

// connClosedMsg reports that the server closed the connection.
type connClosedMsg struct{}

type updateAvailableMsg string

// app is the root model. It routes messages to the current screen and ends
// the program on detach, on a server error, or when the connection closes.
type app struct {
	approvedLeave  tea.Msg
	screen         Screen
	back           Screen // the screen settings temporarily covers
	send           func(api.Message)
	result         Result
	restartAsk     *api.VersionMismatchError
	restartPopup   *confirm.Model
	dir            string // the folder a session opened from the home page starts in
	version        string // Snow's version, for the home page
	updateVersion  string
	checkUpdate    tea.Cmd
	theme          theme.Theme      // the theme currently shown by the client
	configTheme    theme.Theme      // the last theme loaded from or saved to config
	sessOpts       []session.Option // what a session screen gets besides the theme, such as keys
	keys           *keys.Table      // the key table, so the home page names the prefix; nil means the defaults
	saveTheme      func(name string) error
	configPath     string    // the config file to watch for a new theme; "" watches nothing
	configMod      time.Time // when the config file last changed, as last seen
	settingsLoadID uint64    // rejects config snapshots from an earlier settings screen
	profile        *tea.ColorProfileMsg
	sessions       *api.SessionList // the last list, for a screen opened later
	agents         *api.AgentList   // the last list, for a screen opened later
	opening        bool             // a session is being opened; its Layout has not come
	openName       string           // the session being opened; "" for a new numbered one
	leftName       string           // the session shown when the opening began
	runtimeProbeID string           // home-page Claude readiness request still in flight
	focused        bool             // the terminal has focus
	focusReport    bool             // the terminal reports focus changes; see api.ClientFocus
	lost           bool             // the connection closed; the screen says so until a key
	cols, rows     int

	sessionStartChoices bool // server can honor explicit first-pane and layout choices

	terminalBackground bool
	originalForeground color.Color
	originalBackground color.Color
	paintedDefaults    bool
}

// newHomeApp returns an app that starts on the home page. Opening a session
// there attaches and switches to the session screen. A terminal starts in the
// foreground, and many send no event when Bubble Tea starts reporting focus,
// so the app starts focused. It asks the terminal whether it reports focus
// before it sets View.ReportFocus; an unsupported terminal reports that it is
// not focused, so the server never mistakes it for a watching user.
func newHomeApp(send func(api.Message), version, dir string, th theme.Theme, opts ...session.Option) *app {
	h := home.New(version, th)
	h.SetFolder(dir)
	return &app{screen: h, send: send, dir: dir, version: version, theme: th, configTheme: th, sessOpts: opts, focused: true}
}

// setKeys gives the home page, now and when it comes back, the key table.
func (a *app) setKeys(t *keys.Table) {
	a.keys = t
	for _, screen := range []Screen{a.screen, a.back} {
		if h, ok := screen.(*home.Model); ok {
			h.SetKeys(t)
		}
	}
}

// newSession returns a session screen with the app's theme and options.
func (a *app) newSession() *session.Model {
	return session.New(a.send, append([]session.Option{session.WithTheme(a.theme)}, a.sessOpts...)...)
}

func (a *app) screenForEvents() Screen {
	if a.back != nil {
		return a.back
	}
	return a.screen
}

func (a *app) updateScreen(msg tea.Msg) tea.Cmd {
	target, currentScreen := a.screen, true
	if a.back != nil {
		switch msg.(type) {
		case tea.KeyPressMsg, tea.MouseMsg, tea.WindowSizeMsg:
		default:
			target, currentScreen = a.back, false
		}
	}
	cmd := target.Update(msg)
	if a.approvedLeave != nil {
		next := a.approvedLeave
		a.approvedLeave = nil
		return tea.Batch(cmd, func() tea.Msg { return confirmedLeave{next} })
	}
	if currentScreen {
		if current, ok := target.(interface{ CurrentTheme() theme.Theme }); ok {
			a.theme = current.CurrentTheme()
			a.setScreenBackground(target)
		}
	}
	return cmd
}

// themeSaveFailedMsg reports that a theme was applied but not saved.
type themeSaveFailedMsg struct{ err error }

type settingsConfigMsg struct {
	id  uint64
	cfg config.Config
	err error
}

func loadSettingsConfig(path string, id uint64) tea.Cmd {
	return func() tea.Msg {
		if path == "" {
			return settingsConfigMsg{id: id, cfg: config.Defaults()}
		}
		cfg, err := config.Load(path)
		if err != nil {
			cfg = config.Defaults()
		}
		return settingsConfigMsg{id: id, cfg: cfg, err: err}
	}
}

// useTheme makes the theme called name the app's, for screens opened from
// now on, and saves it in the background: writing a file must not hold up
// the screen.
func (a *app) useTheme(name string) tea.Cmd {
	th, err := theme.Named(name)
	if err != nil {
		return nil
	}
	a.theme = th
	a.configTheme = th
	save := a.saveTheme
	if save == nil {
		return nil
	}
	return func() tea.Msg {
		if err := save(th.Name); err != nil {
			return themeSaveFailedMsg{err}
		}
		return nil
	}
}

// show makes s the current screen, at the terminal's size and colors: the
// terminal reports its colors once, at start, so a later screen needs them
// passed on.
func (a *app) show(s Screen) {
	s.SetSize(a.cols, a.rows)
	a.setScreenBackground(s)
	if a.profile != nil {
		s.Update(*a.profile)
	}
	a.screen = s
}

// leave detaches from the session, which keeps running, and shows the home
// page.
func (a *app) leave() {
	a.send(&api.Detach{})
	// The list from before attaching is old; the server sends a new one
	// for the Detach.
	a.sessions = nil
	a.showHome("")
}

// showHome shows a new home page with the last session list and notice, if
// any.
func (a *app) showHome(notice string) {
	a.back = nil
	a.theme = a.configTheme
	h := home.New(a.version, a.theme)
	h.SetFolder(a.dir)
	if a.keys != nil {
		h.SetKeys(a.keys)
	}
	h.SetNotice(notice)
	h.SetUpdateVersion(a.updateVersion)
	a.show(h)
	if a.sessions != nil {
		h.Update(a.sessions)
	}
}

func (a *app) setHomeNotice(notice string) {
	if h, ok := a.screen.(*home.Model); ok {
		h.SetNotice(notice)
	}
}

// attach sends the session request to the server and
// then reports where the terminal stands. The server skips a notification
// for a pane a focused client shows, so it must not wait for a later focus
// event: many terminals send none until the focus changes.
func (a *app) attach(request api.Attach) {
	if request.Dir == "" {
		request.Dir = a.dir
	}
	a.send(&request)
	a.send(&api.ClientFocus{Focused: a.focused})
}

// open sends request and shows a new session screen for it. request.Pane,
// when set, is a pane of that session to focus, as when the user picks an
// agent in the needs-you inbox.
func (a *app) open(request api.Attach, layout, runtimeConnection string) {
	a.back = nil
	s := a.newSession()
	if request.Create && layout != "" {
		s.SetPendingLayout(layout)
	}
	if request.Create && runtimeConnection != "" {
		s.SetPendingRuntime(runtimeConnection)
	}
	a.attach(request)
	a.opening, a.openName, a.leftName = true, request.Session, a.result.Session
	a.result.Detached = false
	a.show(s)
	if a.sessions != nil {
		s.Update(a.sessions)
	}
	// The server sends the agent list only when it changes, so a detach
	// keeps it current.
	if a.agents != nil {
		s.Update(a.agents)
	}
}

// attachStart attaches to the session Run started for and shows its screen.
// It reports focus too, so a client started in the foreground never gets a
// notification for the pane it shows.
func (a *app) attachStart(session string) {
	a.back = nil
	a.attach(api.Attach{Session: session, Create: true})
	a.screen = a.newSession()
}

// staleLayout reports whether l belongs to another session than the one
// being opened: a Layout of the session left, sent before the server saw
// the Detach. Taking it would end the opening early, so a refused attach
// would no longer be recognized.
func (a *app) staleLayout(l *api.Layout) bool {
	if !a.opening {
		return false
	}
	if a.openName != "" {
		return l.Session != a.openName
	}
	return a.leftName != "" && l.Session == a.leftName
}

// refusedOpen reports whether e refuses the attach the home page asked for.
// The server answers an attach with a Layout or with one of these.
func (a *app) refusedOpen(e *api.Error) bool {
	if !a.opening {
		return false
	}
	// A server predating folder-based runtime lists refuses the home-page
	// readiness probe with this error while Attach may still be succeeding.
	if e.Code == api.CodeBadCommand && e.Message == api.ErrInvalidRuntime.Error() {
		return false
	}
	switch e.Code {
	case api.CodeNoSession, api.CodeAttachFailed, api.CodeBadCommand:
		return true
	}
	return false
}

func (a *app) Init() tea.Cmd {
	// Ask whether the terminal reports focus events. Some do not, and some
	// multiplexers need them turned on. Until an answer says otherwise, the
	// app keeps View.ReportFocus false.
	cmds := []tea.Cmd{tea.Raw(ansi.RequestModeFocusEvent), tea.RequestForegroundColor, tea.RequestBackgroundColor}
	if a.configPath != "" {
		cmds = append(cmds, watchTheme(a.configPath, a.configMod))
	}
	if a.checkUpdate != nil {
		cmds = append(cmds, a.checkUpdate)
	}
	return tea.Batch(cmds...)
}

type confirmedLeave struct{ msg tea.Msg }

func (a *app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if approved, ok := msg.(confirmedLeave); ok {
		msg = approved.msg
	} else {
		switch msg.(type) {
		case home.QuitMsg, session.DetachMsg, session.SwitchMsg:
			if s, ok := a.screenForEvents().(*session.Model); ok && s.GuardLeave(func() { a.approvedLeave = msg }) {
				return a, nil
			}
		}
	}
	if a.lost {
		return a, a.lostUpdate(msg)
	}
	if a.restartPopup != nil {
		switch msg := msg.(type) {
		case tea.KeyPressMsg:
			if msg.Code == 'c' && msg.Mod == tea.ModCtrl {
				return a, a.restartResult(confirm.No)
			}
			return a, a.restartResult(a.restartPopup.Key(msg.Key()))
		case tea.PasteMsg:
			return a, nil
		case tea.MouseMsg:
			click, ok := msg.(tea.MouseClickMsg)
			if !ok || click.Button != tea.MouseLeft {
				return a, nil
			}
			return a, a.restartResult(a.restartPopup.Click(a.theme, a.cols, a.rows, click.X, click.Y))
		}
	}
	switch msg := msg.(type) {
	case updateAvailableMsg:
		a.updateVersion = string(msg)
		for _, screen := range []Screen{a.screen, a.back} {
			if h, ok := screen.(*home.Model); ok {
				h.SetUpdateVersion(a.updateVersion)
			}
		}
		return a, nil
	case tea.WindowSizeMsg:
		a.cols, a.rows = msg.Width, msg.Height
		a.screen.SetSize(msg.Width, msg.Height)
		if cols, rows, ok := acceptedSize(msg.Width, msg.Height); ok {
			a.send(&api.Resize{Cols: cols, Rows: rows})
		}
		return a, nil
	case tea.ColorProfileMsg:
		a.profile = &msg
		a.trackDefaultColors()
		if a.back != nil {
			a.screen.Update(msg)
			return a, a.back.Update(msg)
		}
	case tea.ForegroundColorMsg:
		if a.originalForeground == nil {
			a.originalForeground = msg.Color
		}
		a.trackDefaultColors()
		return a, nil
	case tea.BackgroundColorMsg:
		if a.originalBackground == nil {
			a.originalBackground = msg.Color
		}
		a.trackDefaultColors()
		return a, nil
	case tea.ModeReportMsg:
		if msg.Mode != ansi.ModeFocusEvent {
			return a, nil
		}
		a.focusReport = !msg.Value.IsNotRecognized()
		if !a.focusReport {
			// Without focus reports a smart terminal cannot be told from a
			// background one, so the server must never skip a notification.
			a.focused = false
			a.send(&api.ClientFocus{Focused: false})
		}
		return a, nil
	case tea.FocusMsg:
		a.focused = true
		a.send(&api.ClientFocus{Focused: true})
		return a, nil
	case tea.BlurMsg:
		a.focused = false
		a.send(&api.ClientFocus{Focused: false})
		return a, nil
	case *api.SessionList:
		a.sessions = msg
	case *api.AgentList:
		a.agents = msg
	case *api.RuntimeConnections:
		if msg.Pane == 0 && msg.RequestID == a.runtimeProbeID {
			a.runtimeProbeID = ""
		}
		return a, a.updateScreen(msg)
	case *api.Layout:
		if a.staleLayout(msg) {
			return a, nil
		}
		a.result.Session = msg.Session
		a.opening = false
	case *api.Error:
		if a.runtimeProbeID != "" && msg.Code == api.CodeBadCommand && msg.Message == api.ErrInvalidRuntime.Error() {
			a.runtimeProbeID = ""
			return a, nil
		}
		if a.refusedOpen(msg) {
			// The session ended, or the name was refused, between the
			// list and the click: go back to choosing.
			a.opening = false
			a.showHome(msg.Message)
			return a, nil
		}
		switch msg.Code {
		case api.CodeSessionEnded:
			// An end sent before the user left the session arrives after:
			// the home page or the session being opened stays.
			if _, on := a.screenForEvents().(*session.Model); !on || a.opening {
				return a, nil
			}
			// The server keeps the connection, detached; the session and
			// the list naming it are gone.
			a.result, a.sessions = Result{}, nil
			a.showHome(msg.Message)
			return a, nil
		case api.CodeBadHandshake, api.CodeNoSession, api.CodeAttachFailed:
			// No session is left to show: end the client with the reason.
			a.result.Err = msg
			return a, tea.Quit
		default:
			// A refused request changes nothing, and a notice is only
			// information; the screen shows either. A refused login goes
			// to the login picker, which keeps the key, or to the status
			// bar when no picker waits. A code this client does not know
			// stays here too: ending on it would turn each new code into
			// a crash until someone listed it (#238).
			return a, a.updateScreen(msg)
		}
	case connClosedMsg:
		// An error set before means the client already quits for it.
		if a.result.Err != nil {
			return a, tea.Quit
		}
		// Say so on the screen and wait for a key: a terminal window that
		// closes when snow exits would hide the printed line. This holds
		// after a detach too, since the detached sessions are gone.
		a.result.Err = ErrConnectionLost
		a.lost = true
		return a, nil
	case *api.Welcome:
		a.sessionStartChoices = msg.SessionStartChoices
		return a, nil
	case home.OpenMsg:
		if msg.Create && msg.Runtime != "" && !a.sessionStartChoices {
			a.setHomeNotice("Restart the Snow server to use these session choices.")
			return a, nil
		}
		connection := ""
		if msg.Runtime == newsession.StartClaudeCode {
			connection = msg.Connection
		}
		request := api.Attach{Session: msg.Session, Create: msg.Create, Dir: msg.Dir, Profile: msg.Profile}
		if msg.Create && msg.Runtime != "" {
			request.FirstKind = api.PaneChat
			request.SkipProjectLayout = true
			if msg.Runtime == newsession.StartShell {
				request.FirstKind = api.PaneTerminal
			}
		}
		a.open(request, msg.Layout, connection)
		if msg.Create && msg.Runtime == newsession.StartShell {
			if s, ok := a.screen.(*session.Model); ok {
				s.SetPendingShell()
			}
		}
		if msg.Login {
			if s, ok := a.screen.(*session.Model); ok {
				s.WaitForLogin()
			}
		}
		return a, nil
	case home.SendMsg:
		if request, ok := msg.Msg.(*api.RuntimeRequest); ok && request.Pane == 0 && request.Action == api.RuntimeList {
			a.runtimeProbeID = request.RequestID
		}
		a.send(msg.Msg)
		return a, nil
	case command.ThemeMsg:
		// The open screen draws with it at once; screens opened later
		// get it from useTheme.
		if th, err := theme.Named(msg.Name); err == nil {
			a.applyTheme(th)
		}
		return a, a.useTheme(msg.Name)
	case command.PreviewThemeMsg:
		current, ok := a.screen.(interface{ CurrentTheme() theme.Theme })
		if !ok || current.CurrentTheme().Name != msg.Theme.Name {
			return a, nil
		}
		a.previewTheme(msg.Theme)
		return a, nil
	case command.SettingsMsg:
		if a.back == nil {
			a.settingsLoadID++
			s := settings.New([]settings.Group{themegroup.New(a.theme)})
			s.SetTheme(a.theme)
			a.back = a.screen
			a.show(s)
			return a, loadSettingsConfig(a.configPath, a.settingsLoadID)
		}
		return a, nil
	case settingsConfigMsg:
		if s, ok := a.screen.(*settings.Model); ok && a.back != nil && msg.id == a.settingsLoadID {
			s.AddGroups([]settings.Group{
				panegroup.NewProfiles(msg.cfg),
				panegroup.NewScrollback(msg.cfg),
			})
			if msg.err != nil {
				s.SetNotice("Using defaults. Config could not be read: " + msg.err.Error())
			}
		}
		return a, nil
	case settings.CloseMsg:
		if a.back != nil {
			a.settingsLoadID++
			s := a.back
			a.back = nil
			a.show(s)
		}
		return a, nil
	case configCheckedMsg:
		a.configMod = msg.mod
		var notice tea.Cmd
		if msg.err != nil {
			text := "Could not apply the changed config theme: " + msg.err.Error()
			switch s := a.screenForEvents().(type) {
			case *home.Model:
				s.SetNotice(text)
			case *session.Model:
				notice = s.ShowError(text)
			}
		}
		if msg.background != "" {
			a.terminalBackground = msg.background == config.BackgroundTerminal
			a.trackDefaultColors()
		}
		if msg.th != nil && msg.th.Name != a.configTheme.Name {
			if s, ok := a.screen.(*settings.Model); ok {
				s.SetCommittedTheme(*msg.th)
			}
			a.applyTheme(*msg.th)
		}
		if a.configPath == "" {
			return a, notice
		}
		return a, tea.Batch(watchTheme(a.configPath, a.configMod), notice)
	case themeSaveFailedMsg:
		text := ui.Problem("The theme is in use but was not saved", msg.err)
		if s, ok := a.screen.(*settings.Model); ok {
			s.SetNotice(text)
			return a, nil
		}
		switch s := a.screenForEvents().(type) {
		case *home.Model:
			s.SetNotice(text)
		case *session.Model:
			return a, s.ShowError(text)
		}
		return a, nil
	case home.QuitMsg:
		a.result.Running = a.countRunning()
		if a.countRunningClaudeChats() > 0 {
			// Shutdown stops every session, so none is still running when Snow exits.
			a.send(&api.Shutdown{})
			a.result.Running = 0
		}
		return a, tea.Quit
	case session.DetachMsg:
		a.result.Detached = true
		a.leave()
		return a, nil
	case session.SwitchMsg:
		// Detach first: if the attach is refused, the client is left
		// attached to nothing, which matches the home page it then shows.
		a.send(&api.Detach{})
		a.open(api.Attach{Session: msg.Session, Create: msg.Create, Pane: msg.Pane}, "", "")
		return a, nil
	}
	return a, a.updateScreen(msg)
}

func (a *app) countRunning() int {
	if a.sessions == nil {
		return 0
	}
	count := 0
	for _, s := range a.sessions.Sessions {
		if s.State == api.StateRunning {
			count++
		}
	}
	return count
}

func (a *app) countRunningClaudeChats() int {
	if a.sessions == nil {
		return 0
	}
	count := 0
	for _, session := range a.sessions.Sessions {
		if session.State == api.StateRunning {
			count += session.RunningClaudeChats
		}
	}
	return count
}

// View shows the screen and names the session in the terminal's title, so
// the tab says which session it is. Bubble Tea clears the title on exit.
func (a *app) View() tea.View {
	var v tea.View
	if a.lost {
		v = a.lostView()
	} else {
		v = a.screen.View()
		v.Content = a.restartView(v.Content)
	}
	v.BackgroundColor, v.ForegroundColor = a.defaultColors()
	v.AltScreen = true
	// Focus and blur events tell the server whether the user looks at an
	// agent's pane, so it can skip a notification for it. Ask for them only
	// once the terminal says it reports them.
	v.ReportFocus = a.focusReport
	v.WindowTitle = "snow"
	if a.result.Session != "" {
		v.WindowTitle = "snow: " + a.result.Session
	}
	return v
}
