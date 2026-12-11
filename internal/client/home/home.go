// Package home is the home page: Snow's wordmark, an input box to open or
// create a session, the running sessions, and key hints. It is the screen
// plain `snow` opens, and it can be replaced without touching other screens.
package home

import (
	"image/color"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/emmyfong/snow/internal/client/command"
	"github.com/emmyfong/snow/internal/client/confirm"
	"github.com/emmyfong/snow/internal/client/keys"
	"github.com/emmyfong/snow/internal/client/newsession"
	"github.com/emmyfong/snow/internal/client/picker"
	"github.com/emmyfong/snow/internal/client/sessionlist"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/themepick"
	"github.com/emmyfong/snow/pkg/api"
)

// OpenMsg asks the client to attach to Session, creating it when Create is
// set. An empty Session with Create starts a numbered session.
type OpenMsg struct {
	Profile    string
	Session    string
	Create     bool
	Dir        string
	Layout     string
	Runtime    string
	Connection string
	Login      bool // open the login picker in the new session's chat pane
}

// QuitMsg asks the client to leave Snow.
type QuitMsg struct{}

// Model is the home page.
type Model struct {
	version            string
	updateVersion      string
	folder             string
	theme              theme.Theme // base adapted to the terminal's colors
	base               theme.Theme // the theme from the config
	now                func() time.Time
	sessions           []api.SessionInfo // most recently used first
	input              string
	selected           int      // index into the shown sessions; -1 means none
	start              int      // highlighted Get started row; -1 for none
	target             string   // the session highlighted when a slash command began
	notes              []string // problems with saved sessions, from the server
	hint               string   // a one-line tip from the server, such as running snow claude setup
	cmdSel             int      // index into the matching commands
	notice             string   // why the last command or request was refused
	tip                string   // a hint in the notice's place, such as where the prefix keys work
	keys               *keys.Table
	help               bool    // the help panel is open
	naming             *naming // the new name /rename asks for, when open
	confirm            *confirm.Model
	leaving            bool
	dialog             *newsession.Model
	runtimes           []api.RuntimeConnection
	runtimeListPending bool
	runtimeListSeq     uint64
	runtimeListID      string
	environmentRequest string
	killing            string                // the session the open popup would end
	themePick          *themepick.Model      // the theme list is open
	profile            *colorprofile.Profile // the terminal's colors, once known
	cols, rows         int

	paintedBackground color.Color
}

// New returns the home page for Snow version, drawn with th.
func New(version string, th theme.Theme) *Model {
	return &Model{version: version, theme: th, base: th, now: time.Now, selected: -1, start: -1, keys: keys.Default()}
}

// SetKeys sets the key table, so the page names the configured prefix.
func (m *Model) SetKeys(t *keys.Table) { m.keys = t }

// SetNotice shows text under the input, such as why a session could not be
// opened.
func (m *Model) SetNotice(text string) { m.notice = text }

// SetUpdateVersion shows a newer release in the home page's hint row.
func (m *Model) SetUpdateVersion(tag string) { m.updateVersion = tag }

// SetFolder sets the folder prefilled in the new-session dialog.
func (m *Model) SetFolder(folder string) { m.folder = folder }

// SetSize sets the screen size in cells.
func (m *Model) SetSize(cols, rows int) {
	m.cols, m.rows = cols, rows
	m.dropHiddenSession()
	if m.dialog == nil {
		return
	}
	m.dialog.SetSize(cols, rows)
	if box, _, _ := m.dialog.View(m.theme, cols, rows); box == "" {
		m.dialog = nil
		m.environmentRequest = ""
		m.notice = "Window too small for the new-session dialog"
	}
}

// Update handles the session list, keys, and clicks.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.ColorProfileMsg:
		m.profile = &msg.Profile
		m.setBase(m.base)
	case *api.SessionList:
		m.notes, m.hint = msg.Notes, msg.Hint
		chosen := ""
		if shown := m.shown(); m.selected >= 0 && m.selected < len(shown) {
			chosen = shown[m.selected].Name
		}
		m.sessions = sessionlist.Sort(msg.Sessions)
		// The new list may be in another order: keep the highlight on the
		// same session, or drop it when that session is gone.
		m.selected = slices.IndexFunc(m.shown(), func(s api.SessionInfo) bool { return s.Name == chosen })
		if !m.showStarters() {
			m.start = -1
		}
		m.dropHiddenSession()
	case *api.EnvironmentList:
		if m.dialog != nil && m.environmentRequest != "" && msg.RequestID == m.environmentRequest {
			m.environmentRequest = ""
			m.dialog.SetEnvironments(msg.Options, msg.Selected)
			return m.requestDialogRuntimes()
		}
	case *api.FolderCompletion:
		if m.dialog != nil {
			m.dialog.SetFolderCompletion(msg)
		}
	case environmentTimeoutMsg:
		if m.dialog != nil && m.environmentRequest != "" && msg.id == m.environmentRequest {
			m.environmentRequest = ""
			m.dialog.SetEnvironmentNoAnswer()
		}
	case *api.RuntimeConnections:
		if msg.Pane == 0 && msg.Agent == api.AgentClaude && msg.RequestID == m.runtimeListID {
			m.runtimeListPending = false
			m.runtimes = append([]api.RuntimeConnection(nil), msg.Connections...)
			if m.dialog != nil {
				m.dialog.SetRuntimes(m.runtimes)
			}
		}
	case *api.Error:
		if m.runtimeListPending && msg.Code == api.CodeBadCommand && msg.Message == api.ErrInvalidRuntime.Error() {
			m.runtimeListPending = false
			return nil
		}
		// A refused rename or kill, or a late login or logout refusal; the
		// server says why.
		m.notice = msg.Message
	case tea.KeyPressMsg:
		return m.key(msg.Key())
	case tea.PasteMsg:
		m.paste(msg.Content)
	case tea.MouseClickMsg:
		return m.click(msg)
	}
	return nil
}

// click handles a left click: a popup button, a command row (completed,
// or run when it takes no argument), a Get started row (run), or a session
// row (opened, or picked and the command run, under a command that acts on
// a session).
func (m *Model) click(msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	if m.dialog != nil {
		return m.dialogInput(func() picker.Result { return m.dialog.Click(m.theme, m.cols, m.rows, msg.X, msg.Y) })
	}
	if m.confirm != nil {
		return m.confirmResult(m.confirm.Click(m.theme, m.cols, m.rows, msg.X, msg.Y))
	}
	if m.help {
		m.help = false
		return nil
	}
	if m.naming != nil {
		return nil
	}
	p := m.layout()
	if i, ok := p.sessions.rowAt(msg.Y); ok && m.pickingSession() {
		m.target = m.sessions[i].Name
		return m.runCommand()
	}
	if cmd, ok := m.starterClick(p, msg.Y); ok {
		return cmd
	}
	i, ok := p.list.rowAt(msg.Y)
	if !ok {
		return nil
	}
	if m.themePick != nil {
		m.pickTheme(m.themePick.Move(i - m.themePick.Selected()))
		return m.keepTheme()
	}
	if m.commanding() {
		c := m.matches()[i]
		m.complete(c)
		if c.Args == "" {
			return m.runCommand()
		}
		return nil
	}
	return openCmd(OpenMsg{Session: m.shown()[i].Name})
}

func (m *Model) key(k tea.Key) tea.Cmd {
	if m.dialog != nil {
		return m.dialogInput(func() picker.Result { return m.dialog.Key(k) })
	}
	if m.confirm != nil {
		return m.confirmResult(m.confirm.Key(k))
	}
	if m.themePick != nil {
		return m.pickerKey(k)
	}
	if m.help {
		// Any key closes the help; it holds nothing to act on.
		m.help = false
		return nil
	}
	m.notice, m.tip = "", ""
	if m.naming != nil {
		return m.namingKey(k)
	}
	if m.commanding() {
		if cmd, ok := m.commandKey(k); ok {
			return cmd
		}
	}
	if cmd, ok := m.starterKey(k); ok {
		return cmd
	}
	switch {
	case k.Code == 'c' && k.Mod == tea.ModCtrl:
		return m.askLeave()
	case m.keys.IsPrefix(k) && k.Text == "":
		// The help lists the prefix keys; without this the prefix did
		// nothing here.
		m.tip = m.keys.PrefixLabel() + " keys work inside a session. Press Enter to open one."
	case k.Code == tea.KeyEscape:
		if m.input == "" {
			return m.askLeave()
		}
		m.input, m.selected, m.target, m.cmdSel = "", -1, "", 0
	case k.Code == tea.KeyEnter:
		if m.input == "" && m.selected < 0 {
			return m.openNewSession()
		}
		return m.open(m.choice())
	case k.Code == tea.KeyUp:
		if m.selected > 0 {
			m.selected--
		}
	case k.Code == tea.KeyDown:
		if m.selected < len(m.shown())-1 {
			m.selected++
		}
	default:
		if s, ok := keys.Edit(m.input, k); ok {
			m.setInput(s)
		}
	}
	return nil
}

func (m *Model) openNewSession() tea.Cmd {
	dialog := newsession.New(m.folder)
	dialog.SetSize(m.cols, m.rows)
	m.runtimes = nil
	if box, _, _ := dialog.View(m.theme, m.cols, m.rows); box == "" {
		m.notice = "Window too small for the new-session dialog"
		return nil
	}
	m.dialog = dialog
	runtime := m.requestDialogRuntimes()
	return tea.Batch(runtime, m.requestEnvironments())
}

func (m *Model) dialogResult(result picker.Result) tea.Cmd {
	switch result {
	case picker.Accepted:
		choice := m.dialog.Choice()
		m.dialog = nil
		m.environmentRequest = ""
		runtime := choice.Start
		return openCmd(OpenMsg{Create: true, Profile: choice.Profile, Dir: choice.Folder, Layout: choice.Layout, Runtime: runtime, Connection: choice.Connection})
	case picker.Cancelled:
		m.dialog = nil
		m.environmentRequest = ""
	}
	return nil
}

// setInput changes the input to s. A "/" that starts the input begins a
// command, which acts on the session highlighted now; editing clears the
// highlight.
func (m *Model) setInput(s string) {
	if m.input == "" && strings.HasPrefix(s, "/") {
		m.target = ""
		if shown := m.shown(); m.selected >= 0 && m.selected < len(shown) {
			m.target = shown[m.selected].Name
		}
	}
	m.input, m.selected, m.start, m.cmdSel = s, -1, -1, 0
}

// choice is what Enter opens: the selected session, else the typed name
// (attached if it exists, created if not), else a new numbered session.
func (m *Model) choice() OpenMsg {
	if shown := m.shown(); m.selected >= 0 && m.selected < len(shown) {
		return OpenMsg{Session: shown[m.selected].Name}
	}
	name := strings.TrimSpace(m.input)
	if name == "" {
		return OpenMsg{}
	}
	for _, s := range m.sessions {
		if s.Name == name {
			return OpenMsg{Session: name}
		}
	}
	return OpenMsg{Session: name, Create: true}
}

// shown returns the sessions whose names contain the typed text.
func (m *Model) shown() []api.SessionInfo {
	q := strings.ToLower(strings.TrimSpace(m.input))
	if q == "" {
		return m.sessions
	}
	var out []api.SessionInfo
	for _, s := range m.sessions {
		if strings.Contains(strings.ToLower(s.Name), q) {
			out = append(out, s)
		}
	}
	return out
}

func openCmd(o OpenMsg) tea.Cmd { return func() tea.Msg { return o } }

// open opens o, unless its name would be refused: then the notice says why.
func (m *Model) open(o OpenMsg) tea.Cmd {
	var err error
	if o.Create && o.Session != "" {
		err = api.ValidNewSessionName(o.Session)
	} else {
		err = api.ValidSessionName(o.Session)
	}
	if err != nil {
		m.notice = "Cannot use this session name: " + command.Reason(err)
		return nil
	}
	return openCmd(o)
}
