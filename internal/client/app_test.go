package client

import (
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/emmyfong/snow/internal/client/command"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/emmyfong/snow/internal/client/home"
	"github.com/emmyfong/snow/internal/client/keys"
	"github.com/emmyfong/snow/internal/client/newsession"
	"github.com/emmyfong/snow/internal/client/session"
	"github.com/emmyfong/snow/internal/client/settings"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/config"
	"github.com/emmyfong/snow/pkg/api"
)

func TestWindowTitleNamesTheSession(t *testing.T) {
	send := func(api.Message) {}
	a := &app{screen: session.New(send), send: send}
	if got := a.View().WindowTitle; got != "snow" {
		t.Fatalf("title before attaching = %q, want snow", got)
	}
	a.Update(&api.Layout{Session: "work", Active: 1, Windows: []api.WindowInfo{{Index: 1, Panes: []api.PaneInfo{{ID: 1, Rect: api.Rect{W: 80, H: 24}}}}}})
	if got := a.View().WindowTitle; got != "snow: work" {
		t.Fatalf("title = %q, want %q", got, "snow: work")
	}
}

func TestHugeTerminalSendsAcceptedSize(t *testing.T) {
	var sent []api.Message
	send := func(m api.Message) { sent = append(sent, m) }
	a := &app{screen: session.New(send), send: send}
	a.Update(tea.WindowSizeMsg{Width: 5000, Height: 2000})
	r, ok := sent[len(sent)-1].(*api.Resize)
	if !ok {
		t.Fatalf("sent %T, want *api.Resize", sent[len(sent)-1])
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("client sent a size the server rejects: %v", err)
	}
}

// TestUnknownSizeNotSent: without a terminal, Bubble Tea reports 0x0. That
// must not shrink a shared session to one cell.
func TestUnknownSizeNotSent(t *testing.T) {
	var sent []api.Message
	send := func(m api.Message) { sent = append(sent, m) }
	a := &app{screen: session.New(send), send: send}
	a.Update(tea.WindowSizeMsg{Width: 0, Height: 0})
	if len(sent) != 0 {
		t.Fatalf("sent %v for an unknown size, want nothing", sent)
	}
}

// TestSessionEndShowsHome: when the attached session ends, as when its last
// pane exits, the client shows the home page with a note instead of quitting.
func TestSessionEndShowsHome(t *testing.T) {
	send := func(api.Message) {}
	a := &app{screen: session.New(send), send: send}
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	a.Update(&api.Layout{Session: "work", Active: 1, Windows: []api.WindowInfo{{Index: 1, Panes: []api.PaneInfo{{ID: 1, Rect: api.Rect{W: 80, H: 24}}}}}})
	_, cmd := a.Update(&api.Error{Code: api.CodeSessionEnded, Message: "session work ended"})
	if cmd != nil || a.result.Err != nil {
		t.Fatalf("the session end quit Snow: result %+v", a.result)
	}
	if _, ok := a.screen.(*home.Model); !ok {
		t.Fatalf("screen is %T, want the home page", a.screen)
	}
	if !strings.Contains(a.View().Content, "session work ended") {
		t.Fatal("the home page should say the session ended")
	}
	if a.result.Session != "" || a.View().WindowTitle != "snow" {
		t.Fatalf("session %q, title %q: the ended session should be forgotten", a.result.Session, a.View().WindowTitle)
	}
}

// TestLateSessionEndIgnored: an end that arrives after the user left the
// session, for the home page or another session, leaves that screen alone.
func TestLateSessionEndIgnored(t *testing.T) {
	ended := &api.Error{Code: api.CodeSessionEnded, Message: "session work ended"}
	layout := &api.Layout{Session: "work", Active: 1, Windows: []api.WindowInfo{{Index: 1, Panes: []api.PaneInfo{{ID: 1, Rect: api.Rect{W: 80, H: 24}}}}}}

	home1 := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	home1.Update(layout)
	home1.Update(session.DetachMsg{})
	before := home1.screen
	home1.Update(ended)
	if home1.screen != before || !home1.result.Detached {
		t.Fatal("a late end replaced the home page the user detached to")
	}

	opening := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	opening.Update(layout)
	opening.Update(session.SwitchMsg{Session: "api"})
	before = opening.screen
	opening.Update(ended)
	if opening.screen != before || !opening.opening {
		t.Fatal("a late end replaced the session the user is opening")
	}
}

func TestRunRejectsUnknownTheme(t *testing.T) {
	cfg := config.Defaults()
	cfg.Theme.Name = "neon"
	_, err := Run(Options{Config: &cfg})
	if !errors.Is(err, theme.ErrUnknownTheme) {
		t.Fatalf("Run error = %v, want ErrUnknownTheme", err)
	}
}

func TestRunRejectsBadKeyBinding(t *testing.T) {
	cfg := config.Defaults()
	cfg.Keys.Bind = map[string]string{"|": "split-sideways"}
	_, err := Run(Options{Config: &cfg})
	if !errors.Is(err, keys.ErrUnknownAction) {
		t.Fatalf("Run error = %v, want ErrUnknownAction", err)
	}
}

// TestHomeOpensASession: the home page's choice attaches, and the client
// switches to the session screen.
func TestHomeOpensASession(t *testing.T) {
	var sent []api.Message
	send := func(m api.Message) { sent = append(sent, m) }
	a := newHomeApp(send, "v0.1.0", "/src", theme.Default())
	if a.View().WindowTitle != "snow" {
		t.Fatalf("home title %q, want snow", a.View().WindowTitle)
	}
	a.Update(home.OpenMsg{Session: "api", Create: true})
	var at *api.Attach
	for _, m := range sent {
		if m, ok := m.(*api.Attach); ok {
			at = m
		}
	}
	if at == nil || at.Session != "api" || !at.Create || at.Dir != "/src" || at.FirstKind != "" || at.SkipProjectLayout {
		t.Fatalf("sent %#v, want Attach{api, create, /src}", sent)
	}
	if _, ok := a.screen.(*session.Model); !ok {
		t.Fatalf("screen is %T after opening, want the session screen", a.screen)
	}
}

func TestHomeStartsClaudeOnFirstChat(t *testing.T) {
	var sent []api.Message
	a := newHomeApp(func(m api.Message) { sent = append(sent, m) }, "v0.1.0", "/work", theme.Default())
	a.Update(sessionChoiceWelcome(t, true))
	a.Update(home.OpenMsg{Create: true, Dir: "/work", Runtime: newsession.StartClaudeCode, Connection: "ready"})
	a.Update(&api.ChatSnapshot{Pane: 7, Agent: "generation", State: api.ChatStateIdle})
	for _, message := range sent {
		if request, ok := message.(*api.RuntimeRequest); ok {
			if request.Pane != 7 || request.Agent != "generation" || request.Action != api.RuntimeUse || request.Connection != "ready" {
				t.Fatalf("runtime request %+v, want the first chat bound to ready", request)
			}
			return
		}
	}
	t.Fatal("opening Claude Code did not bind the first chat")
}

func TestOpenCarriesFolder(t *testing.T) {
	for _, tc := range []struct {
		name string
		dir  string
		want string
	}{
		{name: "selected folder", dir: "/work/other", want: "/work/other"},
		{name: "default folder", want: "/work/default"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sent []api.Message
			a := newHomeApp(func(m api.Message) { sent = append(sent, m) }, "v0.1.0", "/work/default", theme.Default())
			a.Update(home.OpenMsg{Session: "api", Create: true, Dir: tc.dir})
			for _, msg := range sent {
				if attach, ok := msg.(*api.Attach); ok {
					if attach.Dir != tc.want {
						t.Fatalf("Attach.Dir = %q, want %q", attach.Dir, tc.want)
					}
					return
				}
			}
			t.Fatal("no Attach sent")
		})
	}
}

func TestOpenAppliesLayoutOnlyForNewSession(t *testing.T) {
	for _, create := range []bool{true, false} {
		var sent []api.Message
		a := newHomeApp(func(m api.Message) { sent = append(sent, m) }, "v0.1.0", "/work", theme.Default())
		a.Update(home.OpenMsg{Session: "api", Create: create, Layout: "focus"})
		a.Update(&api.Layout{Session: "api", Active: 1, Windows: []api.WindowInfo{{Index: 1, Panes: []api.PaneInfo{{ID: 7}}}}})
		count := 0
		for _, msg := range sent {
			if cmd, ok := msg.(*api.Command); ok && cmd.Op == api.OpLayout {
				count++
			}
		}
		want := 0
		if create {
			want = 1
		}
		if count != want {
			t.Fatalf("Create=%v sent %d layout commands, want %d", create, count, want)
		}
	}
}

// TestFocusReportsReachTheServer: the terminal's focus events go to the
// server, so it skips a desktop notification for a pane the user already
// sees. A client that opens a session says where the terminal stands right
// away, and asks the terminal whether it reports focus first.
func TestFocusReportsReachTheServer(t *testing.T) {
	var sent []api.Message
	a := newHomeApp(func(m api.Message) { sent = append(sent, m) }, "v0.1.0", "", theme.Default())
	if !a.focused {
		t.Fatal("a terminal starts in the foreground")
	}
	if a.View().ReportFocus {
		t.Fatal("the app must wait for the terminal to report focus support")
	}
	msg := a.Init()()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("Init = %T, want terminal queries", msg)
	}
	found := false
	for _, cmd := range batch {
		if raw, ok := cmd().(tea.RawMsg); ok && raw.Msg == ansi.RequestModeFocusEvent {
			found = true
		}
	}
	if !found {
		t.Fatal("Init did not query focus mode")
	}
	a.Update(tea.ModeReportMsg{Mode: ansi.ModeFocusEvent, Value: ansi.ModeSet})
	if !a.View().ReportFocus {
		t.Fatal("a terminal that reports focus support must get View.ReportFocus")
	}

	a.Update(home.OpenMsg{Session: "api", Create: true})
	n := len(sent)
	if _, ok := sent[n-2].(*api.Attach); !ok {
		t.Fatalf("sent %#v, want Attach before the focus report", sent[n-2])
	}
	if f, ok := sent[n-1].(*api.ClientFocus); !ok || !f.Focused {
		t.Fatalf("sent %#v, want the focused terminal's report after Attach", sent[n-1])
	}

	a.Update(tea.BlurMsg{})
	if f, ok := sent[len(sent)-1].(*api.ClientFocus); !ok || f.Focused {
		t.Fatalf("sent %#v, want ClientFocus{Focused: false}", sent[len(sent)-1])
	}
	a.Update(tea.FocusMsg{})
	if f, ok := sent[len(sent)-1].(*api.ClientFocus); !ok || !f.Focused {
		t.Fatalf("sent %#v, want ClientFocus{Focused: true}", sent[len(sent)-1])
	}
}

// TestUnsupportedFocusReportsNotFocused: a terminal that does not recognize
// the focus mode leaves the app unfocused, so the server never skips a
// notification for a pane nobody watches.
func TestUnsupportedFocusReportsNotFocused(t *testing.T) {
	var sent []api.Message
	a := newHomeApp(func(m api.Message) { sent = append(sent, m) }, "v0.1.0", "", theme.Default())
	a.Update(tea.ModeReportMsg{Mode: ansi.ModeFocusEvent, Value: ansi.ModeNotRecognized})
	if a.focused || a.View().ReportFocus {
		t.Fatalf("focused %v, ReportFocus %v; want both false", a.focused, a.View().ReportFocus)
	}
	if f, ok := sent[len(sent)-1].(*api.ClientFocus); !ok || f.Focused {
		t.Fatalf("sent %#v, want ClientFocus{Focused: false}", sent[len(sent)-1])
	}
}

// TestStartupAttachReportsFocus: the path a client takes without the home
// page attaches and reports focus, so the pane it shows does not notify.
func TestStartupAttachReportsFocus(t *testing.T) {
	var sent []api.Message
	a := newHomeApp(func(m api.Message) { sent = append(sent, m) }, "v0.1.0", "/src", theme.Default())
	a.attachStart("work")
	if len(sent) != 2 {
		t.Fatalf("sent %#v, want Attach and the focus report", sent)
	}
	at, ok := sent[0].(*api.Attach)
	if !ok || at.Session != "work" || !at.Create || at.Dir != "/src" {
		t.Fatalf("sent %#v, want Attach{work, create, /src}", sent[0])
	}
	if f, ok := sent[1].(*api.ClientFocus); !ok || !f.Focused {
		t.Fatalf("sent %#v, want ClientFocus{Focused: true}", sent[1])
	}
}

func TestHomeQuitEndsWithoutASession(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	_, cmd := a.Update(home.QuitMsg{})
	if cmd == nil || a.result.Session != "" || a.result.Err != nil {
		t.Fatalf("quit from home: cmd %v, result %+v", cmd, a.result)
	}
}

func TestHomeQuitStopsServerWhenClaudeIsRunning(t *testing.T) {
	var sent []api.Message
	a := newHomeApp(func(m api.Message) { sent = append(sent, m) }, "v0.1.0", "", theme.Default())
	a.sessions = &api.SessionList{Sessions: []api.SessionInfo{{Name: "runtime", State: api.StateRunning, RunningClaudeChats: 1}}}
	_, cmd := a.Update(home.QuitMsg{})
	if cmd == nil || len(sent) != 1 {
		t.Fatalf("quit command %v sent %#v", cmd, sent)
	}
	if _, ok := sent[0].(*api.Shutdown); !ok {
		t.Fatalf("sent %T, want Shutdown", sent[0])
	}
	if a.result.Running != 0 {
		t.Fatalf("exit line would report %d running sessions after Shutdown stopped them all", a.result.Running)
	}
}

func TestHomeQuitCancelSendsNoShutdown(t *testing.T) {
	var sent []api.Message
	a := newHomeApp(func(m api.Message) { sent = append(sent, m) }, "v0.1.0", "", theme.Default())
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	a.Update(&api.SessionList{Sessions: []api.SessionInfo{{Name: "runtime", State: api.StateRunning, RunningClaudeChats: 1}}})
	sent = nil
	a.Update(tea.KeyPressMsg(tea.Key{Code: 'c', Mod: tea.ModCtrl}))
	boxes := strings.NewReplacer("│", " ", "┌", " ", "┐", " ", "└", " ", "┘", " ", "─", " ")
	if view := strings.Join(strings.Fields(boxes.Replace(ansi.Strip(a.View().Content))), " "); !strings.Contains(view, "Quit closes all sessions.") {
		t.Fatalf("ctrl+c did not open the quit confirmation: %s", view)
	}
	_, cmd := a.Update(tea.KeyPressMsg(tea.Key{Code: 'n', Text: "n"}))
	if cmd != nil {
		t.Fatalf("cancel returned command %#v, want none", cmd())
	}
	for _, m := range sent {
		if _, ok := m.(*api.Shutdown); ok {
			t.Fatal("cancel sent Shutdown, which would stop the Claude run")
		}
	}
}

func TestOldRuntimeListRefusalIsNotTreatedAsAttachFailure(t *testing.T) {
	a := &app{opening: true}
	refusal := &api.Error{Code: api.CodeBadCommand, Message: api.ErrInvalidRuntime.Error()}
	if a.refusedOpen(refusal) {
		t.Fatal("old-server runtime-list refusal was treated as an attach failure")
	}
}

func TestLateOldRuntimeRefusalDoesNotCancelPlainShellStartup(t *testing.T) {
	var sent []api.Message
	a := newHomeApp(func(message api.Message) { sent = append(sent, message) }, "v0.1.0", "/work", theme.Default())
	request := &api.RuntimeRequest{RequestID: "home-check", Agent: api.AgentClaude, Action: api.RuntimeList, Folder: "/work"}
	a.Update(home.SendMsg{Msg: request})
	a.Update(sessionChoiceWelcome(t, true))
	a.Update(home.OpenMsg{Create: true, Dir: "/work", Runtime: newsession.StartShell})
	a.Update(&api.Error{Code: api.CodeBadCommand, Message: api.ErrInvalidRuntime.Error()})
	layout := &api.Layout{Session: "1", Active: 1, Windows: []api.WindowInfo{{Index: 1, Panes: []api.PaneInfo{{ID: 7, Kind: api.PaneTerminal, Focused: true}}}}}
	a.Update(layout)
	a.Update(tea.KeyPressMsg(tea.Key{Code: 'x', Text: "x"}))
	for _, message := range sent {
		if input, ok := message.(*api.Input); ok && input.Pane == 7 && input.Key != nil && input.Key.Text == "x" {
			return
		}
	}
	t.Fatalf("late readiness refusal blocked the first shell: sent=%#v", sent)
}

// openSession takes a home app into session name, as Enter on the home
// page does.
func openSession(t *testing.T, a *app, name string) {
	t.Helper()
	a.Update(home.OpenMsg{Session: name, Create: true})
	a.Update(&api.Layout{Session: name, Active: 0, Windows: []api.WindowInfo{{Index: 0, Panes: []api.PaneInfo{{ID: 1, Focused: true, Rect: api.Rect{W: 80, H: 23}}}}}})
	if _, ok := a.screen.(*session.Model); !ok {
		t.Fatalf("screen is %T, want the session screen", a.screen)
	}
}

// run feeds the message a command produces back into a, as Bubble Tea does.
func run(a *app, cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	_, next := a.Update(cmd())
	return next
}

// TestDetachShowsHome: Ctrl+b d leaves the session running and shows the
// home page; Esc there quits.
func TestDetachShowsHome(t *testing.T) {
	var sent []api.Message
	a := newHomeApp(func(m api.Message) { sent = append(sent, m) }, "v0.1.0", "", theme.Default())
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	openSession(t, a, "api")
	a.Update(session.DetachMsg{})
	if _, ok := sent[len(sent)-1].(*api.Detach); !ok {
		t.Fatalf("sent %#v, want Detach", sent[len(sent)-1])
	}
	if _, ok := a.screen.(*home.Model); !ok {
		t.Fatalf("screen is %T after detach, want the home page", a.screen)
	}
	_, cmd := a.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if cmd != nil || !strings.Contains(a.View().Content, "Leave Snow") {
		t.Fatal("Esc on the home page after detach should ask before leaving")
	}
	_, cmd = a.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if _, ok := cmd().(home.QuitMsg); !ok {
		t.Fatal("confirming the leave popup should quit")
	}
	if !a.result.Detached || a.result.Session != "api" {
		t.Fatalf("result %+v, want detached from api", a.result)
	}
}

func TestQuitCountsRunningSessions(t *testing.T) {
	for _, tt := range []struct {
		name string
		list *api.SessionList
		want int
	}{
		{name: "running and saved", list: &api.SessionList{Sessions: []api.SessionInfo{
			{Name: "api", State: api.StateRunning},
			{Name: "web", State: api.StateRunning},
			{Name: "docs", State: api.StateSaved},
		}}, want: 2},
		{name: "no list"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
			a.sessions = tt.list
			a.Update(home.QuitMsg{})
			if a.result.Running != tt.want {
				t.Fatalf("running count = %d, want %d", a.result.Running, tt.want)
			}
		})
	}
}

// TestNewScreensGetTheColorProfile: the terminal reports its colors once;
// a screen opened later must still adapt to them.
func TestNewScreensGetTheColorProfile(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.Update(tea.ColorProfileMsg{Profile: colorprofile.ANSI})
	if a.profile == nil || a.profile.Profile != colorprofile.ANSI {
		t.Fatal("the app did not keep the color profile for later screens")
	}
}

func TestSettingsEscReturnsToSession(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	openSession(t, a, "api")
	back := a.screen
	a.Update(command.SettingsMsg{})
	if a.back != back || a.screen == back {
		t.Fatal("settings did not keep the existing session screen as its back screen")
	}
	_, cmd := a.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	run(a, cmd)
	if a.screen != back || a.back != nil {
		t.Fatalf("after Esc screen=%T, back=%T; want the same session model restored", a.screen, a.back)
	}
}

func TestSettingsLoadsConfigSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	data := "[profile]\ndefault = \"Ubuntu\"\n[scrollback]\nlines = 5000\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.configPath = path
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	_, cmd := a.Update(command.SettingsMsg{})
	run(a, cmd)
	a.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	a.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	view := a.View().Content
	for _, want := range []string{"Ubuntu", "new panes, after the server restarts"} {
		if !strings.Contains(view, want) {
			t.Errorf("settings view does not show %q:\n%s", want, view)
		}
	}
	if err := os.WriteFile(path, []byte("[profile\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.Update(settings.CloseMsg{})
	_, cmd = a.Update(command.SettingsMsg{})
	run(a, cmd)
	if !strings.Contains(a.View().Content, "Using defaults. Config could not be read:") {
		t.Fatalf("settings did not show a config read notice:\n%s", a.View().Content)
	}
}

func TestSettingsIgnoresAnEarlierConfigSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[profile]\ndefault = \"Ubuntu\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.configPath = path
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	_, oldCmd := a.Update(command.SettingsMsg{})
	oldResult := oldCmd()
	a.Update(settings.CloseMsg{})
	if err := os.WriteFile(path, []byte("[profile]\ndefault = \"Debian\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, currentCmd := a.Update(command.SettingsMsg{})
	a.Update(oldResult)
	a.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	a.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if strings.Contains(a.View().Content, "Ubuntu") || strings.Contains(a.View().Content, "Debian") {
		t.Fatalf("an earlier config snapshot added groups to the new screen:\n%s", a.View().Content)
	}
	run(a, currentCmd)
	a.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	a.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	a.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !strings.Contains(a.View().Content, "Debian") {
		t.Fatalf("the latest config snapshot was not loaded:\n%s", a.View().Content)
	}
}

func TestThemeSaveFailureAppearsInSettings(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.saveTheme = func(string) error { return errors.New("read-only config") }
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	_, cmd := a.Update(command.SettingsMsg{})
	run(a, cmd)
	a.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	a.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	_, cmd = a.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	cmd = run(a, cmd)
	run(a, cmd)
	if !strings.Contains(a.View().Content, "The theme is in use but was not saved: read-only config") {
		t.Fatalf("settings does not show the save failure:\n%s", a.View().Content)
	}
}

func TestSettingsEscapeKeepsExternalThemeChange(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	_, cmd := a.Update(command.SettingsMsg{})
	run(a, cmd)
	a.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	_, cmd = a.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	run(a, cmd)
	dracula, _ := theme.ByName("Dracula")
	a.Update(configCheckedMsg{th: &dracula})
	_, cmd = a.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	run(a, cmd)
	if a.theme.Name != "Dracula" {
		t.Fatalf("settings Esc restored %q, want the externally saved Dracula theme", a.theme.Name)
	}
}

func TestSettingsWatcherRecognizesThemeMatchingPreview(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	_, cmd := a.Update(command.SettingsMsg{})
	run(a, cmd)
	a.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	_, cmd = a.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	run(a, cmd)
	campbell, _ := theme.ByName("Campbell")
	a.Update(configCheckedMsg{th: &campbell})
	a.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if a.theme.Name != "Campbell" {
		t.Fatalf("settings Esc restored %q, want the externally saved Campbell theme", a.theme.Name)
	}
}

func TestSessionEndDiscardsSettingsThemePreview(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	openSession(t, a, "work")
	a.Update(command.SettingsMsg{})
	a.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	_, preview := a.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	run(a, preview)
	if a.theme.Name == a.configTheme.Name {
		t.Fatal("test did not start with a temporary theme preview")
	}
	a.Update(&api.Error{Code: api.CodeSessionEnded, Message: "session work ended"})
	if a.theme.Name != a.configTheme.Name {
		t.Fatalf("home theme = %q, committed theme = %q", a.theme.Name, a.configTheme.Name)
	}
}

func TestStaleSettingsThemePreviewDoesNotOverrideEscape(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.Update(command.SettingsMsg{})
	a.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	_, stalePreview := a.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	_, restore := a.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	run(a, restore)
	run(a, stalePreview)
	if a.theme.Name != theme.Default().Name {
		t.Fatalf("stale preview set theme to %q after Escape", a.theme.Name)
	}
}

func TestPreviewThemeUpdatesPaintedTerminalColors(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	s := session.New(func(api.Message) {}, session.WithTheme(theme.Default()))
	a.screen = s
	a.screen.SetSize(80, 24)
	a.cols, a.rows = 80, 24
	a.profile = &tea.ColorProfileMsg{Profile: colorprofile.TrueColor}
	a.originalForeground, a.originalBackground = color.White, color.Black
	a.Update(&api.Layout{Session: "work", Active: 0, Windows: []api.WindowInfo{{Index: 0, Panes: []api.PaneInfo{{ID: 1, Focused: true, Rect: api.Rect{W: 80, H: 24}}}}}})
	a.Update(tea.KeyPressMsg{Code: 'b', Mod: tea.ModCtrl})
	a.Update(tea.KeyPressMsg{Code: ':', Text: ":"})
	for _, r := range "theme" {
		a.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	a.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	a.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	campbell, _ := theme.ByName("Campbell")
	if a.theme.Name != "Campbell" || a.View().BackgroundColor != campbell.Background || a.View().ForegroundColor != campbell.Text {
		t.Fatalf("preview colors = (%v, %v), theme=%q; want Campbell defaults", a.View().BackgroundColor, a.View().ForegroundColor, a.theme.Name)
	}
	a.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if a.theme.Name != "Frost" || a.View().BackgroundColor != theme.Default().Background {
		t.Fatalf("cancel restored theme=%q, background=%v; want Frost", a.theme.Name, a.View().BackgroundColor)
	}
}

func TestThemePickerUpdatesPaintedBackgroundForContrast(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.originalForeground, a.originalBackground = color.White, color.Black
	a.Update(tea.ColorProfileMsg{Profile: colorprofile.ANSI256})
	for _, r := range "/theme" {
		a.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	a.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	for i := 0; i < 6; i++ {
		a.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	h := a.screen.(*home.Model)
	want, _ := theme.ByName("Nord")
	want = want.ForBackground(colorprofile.ANSI256, want.Background)
	if h.Theme().Muted != want.Muted {
		t.Fatalf("preview theme=%q muted color = %v, want %v adapted to the preview background (paint=%t)", a.theme.Name, h.Theme().Muted, want.Muted, a.paintsDefaultColors())
	}
	a.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := h.Theme().Muted; got != theme.Default().ForBackground(colorprofile.ANSI256, theme.Default().Background).Muted {
		t.Fatalf("Escape muted color = %v, want restored theme's adapted color", got)
	}
}

func TestExternalThemeKeepsPreviewContrastAdapted(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.originalForeground, a.originalBackground = color.White, color.Black
	a.Update(tea.ColorProfileMsg{Profile: colorprofile.ANSI256})
	for _, r := range "/theme" {
		a.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	a.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	for i := 0; i < 6; i++ {
		a.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	h := a.screen.(*home.Model)
	nord, _ := theme.ByName("Nord")
	campbell, _ := theme.ByName("Campbell")
	a.Update(configCheckedMsg{th: &campbell})
	want := nord.ForBackground(colorprofile.ANSI256, nord.Background)
	if h.Theme().Muted != want.Muted {
		t.Fatalf("preview theme=%q muted color = %v, want %v adapted to its background", a.theme.Name, h.Theme().Muted, want.Muted)
	}
	a.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if h.CurrentTheme().Name != campbell.Name {
		t.Fatalf("Escape restored %q, want externally committed %q", h.CurrentTheme().Name, campbell.Name)
	}
}

func TestSettingsPreviewReachesBackScreen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	before := "# preserve this comment\n[theme]\nname = \"Frost\"\n\n[keys]\nprefix = \"C-a\"\n"
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.configPath = path
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	openSession(t, a, "api")
	back := a.screen
	beforeView := back.View().Content
	a.Update(command.SettingsMsg{})
	nord, _ := theme.ByName("Nord")
	a.applyTheme(nord)
	if back.View().Content == beforeView {
		t.Fatal("the session behind settings did not receive the preview theme")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != before {
		t.Fatalf("theme preview changed config: %q, %v", got, err)
	}
}

func TestSettingsServerEventsReachSession(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	openSession(t, a, "api")
	back := a.screen
	a.Update(command.SettingsMsg{})
	a.Update(&api.PaneUpdate{Pane: 1, Lines: []api.LineUpdate{{Row: 0, Text: "server output arrived"}}})
	if a.back != back {
		t.Fatal("a server event replaced the session behind settings")
	}
	a.Update(settings.CloseMsg{})
	if a.screen != back || !strings.Contains(a.View().Content, "server output arrived") {
		t.Fatal("the pane update did not appear when settings closed")
	}
}

func TestSettingsThemeSavesName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	before := "# keep this comment\n[theme]\nname = \"Frost\"\nbackground = \"terminal\"\n\n[keys]\nprefix = \"C-a\"\n"
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.saveTheme = func(name string) error { return config.SetTheme(path, name) }
	a.Update(command.SettingsMsg{})
	a.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	_, cmd := a.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	run(a, cmd)
	_, cmd = a.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	cmd = run(a, cmd)
	run(a, cmd)

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "# keep this comment") || !strings.Contains(string(data), "[keys]") {
		t.Fatalf("theme save removed unrelated config:\n%s", data)
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.Theme.Name != "Campbell" {
		t.Fatalf("config theme after save = %q, err %v; want Campbell", cfg.Theme.Name, err)
	}
}

func TestSettingsThemePreviewDoesNotSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	before := "# keep\n[theme]\nname = \"Frost\"\n\n[keys]\nprefix = \"C-a\"\n"
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.saveTheme = func(name string) error { return config.SetTheme(path, name) }
	a.Update(command.SettingsMsg{})
	a.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	for range 3 {
		_, cmd := a.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		run(a, cmd)
	}
	if a.theme.Name != "Dark+" {
		t.Fatalf("theme preview = %q, want Dark+", a.theme.Name)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != before {
		t.Fatalf("preview changed config: %q, %v", got, err)
	}
}

// TestHomeRequestsReachTheServer: the home page asks the app to send a kill
// or a rename; the app sends it as is.
func TestHomeRequestsReachTheServer(t *testing.T) {
	var sent []api.Message
	a := newHomeApp(func(m api.Message) { sent = append(sent, m) }, "v0.1.0", "", theme.Default())
	kill := &api.KillSession{Session: "api"}
	a.Update(home.SendMsg{Msg: kill})
	if len(sent) != 1 || sent[0] != kill {
		t.Fatalf("sent %v, want the kill request", sent)
	}
}

// TestRefusedOpenReturnsHome: opening a session that just ended (or the
// back session after it was killed) returns to the home page with the
// reason, instead of quitting Snow.
func TestRefusedOpenReturnsHome(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	a.Update(&api.SessionList{Sessions: []api.SessionInfo{{Name: "api"}}})
	a.Update(home.OpenMsg{Session: "api"})
	_, cmd := a.Update(&api.Error{Code: api.CodeNoSession, Message: "no session named api"})
	if cmd != nil || a.result.Err != nil {
		t.Fatalf("a refused open quit Snow: result %+v", a.result)
	}
	if _, ok := a.screen.(*home.Model); !ok {
		t.Fatalf("screen is %T, want the home page", a.screen)
	}
	view := a.View().Content
	if !strings.Contains(view, "no session named api") || !strings.Contains(view, "api") {
		t.Fatal("the home page should show the reason and the last session list")
	}
}

// TestThemeIsAppliedAndSaved: a theme picked on the home page is used by
// screens opened after it and saved; a failed save says so on the page.
func TestThemeIsAppliedAndSaved(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	var saved []string
	a.saveTheme = func(name string) error { saved = append(saved, name); return nil }
	_, cmd := a.Update(command.ThemeMsg{Name: "Nord"})
	run(a, cmd)
	if a.theme.Name != "Nord" || len(saved) != 1 || saved[0] != "Nord" {
		t.Fatalf("theme %q, saved %v; want Nord used and saved", a.theme.Name, saved)
	}
	a.saveTheme = func(string) error { return errors.New("disk full") }
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	_, cmd = a.Update(command.ThemeMsg{Name: "Dracula"})
	run(a, cmd)
	if !strings.Contains(a.View().Content, "disk full") {
		t.Fatal("a failed save is not on the home page")
	}
}

// TestSwitchAttachesOtherSession: a session chosen in the session list
// detaches from this one, which keeps running, and attaches to the other.
func TestSwitchAttachesOtherSession(t *testing.T) {
	var sent []api.Message
	a := newHomeApp(func(m api.Message) { sent = append(sent, m) }, "v0.1.0", "/src", theme.Default())
	openSession(t, a, "api")
	old := a.screen
	n := len(sent)
	a.Update(session.SwitchMsg{Session: "web", Pane: 9})
	if len(sent) != n+3 {
		t.Fatalf("sent %v, want Detach, Attach, then the focus report", sent[n:])
	}
	if _, ok := sent[n].(*api.Detach); !ok {
		t.Fatalf("first sent %#v, want Detach", sent[n])
	}
	at, ok := sent[n+1].(*api.Attach)
	if !ok || at.Session != "web" || at.Create || at.Dir != "/src" || at.Pane != 9 {
		t.Fatalf("then sent %#v, want Attach{web, /src, pane 9}", sent[n+1])
	}
	if _, ok := sent[n+2].(*api.ClientFocus); !ok {
		t.Fatalf("last sent %#v, want the focus report", sent[n+2])
	}
	if _, ok := a.screen.(*session.Model); !ok || a.screen == old || !a.opening || a.result.Detached {
		t.Fatalf("screen %T (new %v), opening %v, detached %v; want a new session screen opening web", a.screen, a.screen != old, a.opening, a.result.Detached)
	}
	a.Update(&api.Layout{Session: "web", Windows: []api.WindowInfo{{Panes: []api.PaneInfo{{ID: 4, Focused: true, Rect: api.Rect{W: 80, H: 23}}}}}})
	if a.View().WindowTitle != "snow: web" {
		t.Fatalf("title %q, want snow: web", a.View().WindowTitle)
	}
}

// TestSwitchRefusedShowsHome: a session that ended between the list and the
// choice leaves the client detached, on the home page with the reason.
func TestSwitchRefusedShowsHome(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	openSession(t, a, "api")
	a.Update(session.SwitchMsg{Session: "web"})
	_, cmd := a.Update(&api.Error{Code: api.CodeNoSession, Message: "no session named web"})
	if cmd != nil || a.result.Err != nil {
		t.Fatalf("a refused switch quit Snow: result %+v", a.result)
	}
	if _, ok := a.screen.(*home.Model); !ok {
		t.Fatalf("screen is %T, want the home page", a.screen)
	}
	if !strings.Contains(a.View().Content, "no session named web") {
		t.Fatal("the home page should say why")
	}
}

// TestSessionListReachesTheSessionScreen: the list the server sends an
// attached client reaches the session screen, which shows it in the list.
func TestSessionListReachesTheSessionScreen(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	openSession(t, a, "api")
	a.Update(&api.SessionList{Sessions: []api.SessionInfo{{Name: "api", State: api.StateRunning}, {Name: "web", State: api.StateRunning}}})
	a.Update(tea.KeyPressMsg{Code: 'b', Mod: tea.ModCtrl})
	a.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	if !strings.Contains(a.View().Content, "web") {
		t.Fatal("the session list does not show web")
	}
}

// TestAgentListReachesALaterSession: the agent list the server sent the
// home page reaches a session opened later, whose board shows it; the
// server sends no new list on attach while nothing changed.
func TestAgentListReachesALaterSession(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	a.Update(&api.AgentList{Agents: []api.AgentInfo{{Session: "api", Window: 0, WindowName: "reviewer", Pane: 1, Kind: api.AgentKindClaudeCode, State: api.AgentIdle}}})
	openSession(t, a, "api")
	a.Update(tea.KeyPressMsg{Code: 'b', Mod: tea.ModCtrl})
	a.Update(tea.KeyPressMsg{Code: 'w', Text: "w"})
	if !strings.Contains(a.View().Content, "reviewer") {
		t.Fatalf("the board does not show the agent:\n%s", a.View().Content)
	}
}

// TestSessionThemeAppliesAndSaves: a theme picked inside a session colors
// the session at once and is saved; a failed save shows in the status bar.
func TestSessionThemeAppliesAndSaves(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	var saved []string
	a.saveTheme = func(name string) error { saved = append(saved, name); return nil }
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	openSession(t, a, "api")
	before := a.View().Content
	_, cmd := a.Update(command.ThemeMsg{Name: "Nord"})
	run(a, cmd)
	if a.theme.Name != "Nord" || len(saved) != 1 || saved[0] != "Nord" {
		t.Fatalf("theme %q, saved %v; want Nord used and saved", a.theme.Name, saved)
	}
	if a.View().Content == before {
		t.Fatal("the session screen still draws with the old theme")
	}
	a.saveTheme = func(string) error { return errors.New("disk full") }
	_, cmd = a.Update(command.ThemeMsg{Name: "Dracula"})
	run(a, cmd)
	if !strings.Contains(a.View().Content, "disk full") {
		t.Fatal("a failed save is not in the status bar")
	}
}

// TestStaleLayoutDuringSwitch: a Layout of the old session, queued before
// the switch, must not end the switch; a refused attach then still shows
// the home page instead of quitting Snow.
func TestStaleLayoutDuringSwitch(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	openSession(t, a, "api")
	a.Update(session.SwitchMsg{Session: "web"})
	stale := &api.Layout{Session: "api", Windows: []api.WindowInfo{{Panes: []api.PaneInfo{{ID: 1, Focused: true, Rect: api.Rect{W: 80, H: 23}}}}}}
	a.Update(stale)
	if !a.opening || a.result.Session != "api" {
		t.Fatalf("opening %v, session %q after the stale layout; want still opening web", a.opening, a.result.Session)
	}
	_, cmd := a.Update(&api.Error{Code: api.CodeNoSession, Message: "no session named web"})
	if cmd != nil || a.result.Err != nil {
		t.Fatalf("the refused switch quit Snow: result %+v", a.result)
	}
	if _, ok := a.screen.(*home.Model); !ok {
		t.Fatalf("screen is %T, want the home page", a.screen)
	}
}

// TestStaleLayoutDuringNewNumbered: while a new numbered session opens, a
// Layout of the old session is dropped; the new one's Layout ends opening.
func TestStaleLayoutDuringNewNumbered(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	openSession(t, a, "api")
	a.Update(session.SwitchMsg{Create: true})
	a.Update(&api.Layout{Session: "api"})
	if !a.opening {
		t.Fatal("a layout of the old session ended the opening")
	}
	a.Update(&api.Layout{Session: "3"})
	if a.opening || a.result.Session != "3" {
		t.Fatalf("opening %v, session %q; want 3 open", a.opening, a.result.Session)
	}
}
