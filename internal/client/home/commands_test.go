package home

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/command"
	"github.com/emmyfong/snow/pkg/api"
)

// TestEveryHomeCommandHasHandler: each command the registry lists for the
// home page does something here.
func TestEveryHomeCommandHasHandler(t *testing.T) {
	for _, c := range command.In(command.Home) {
		if runs[c.Name] == nil {
			t.Errorf("no handler for /%s", c.Name)
		}
	}
}

func TestSettingsCommandOpens(t *testing.T) {
	m := screen(80, 24)
	typeText(m, "/settings")
	if got := enter(m); got != (command.SettingsMsg{}) {
		t.Fatalf("/settings gave %#v, want command.SettingsMsg", got)
	}
}

// msgOf runs cmd and returns its message, or nil.
func msgOf(cmd tea.Cmd) tea.Msg {
	if cmd == nil {
		return nil
	}
	return cmd()
}

func enter(m *Model) tea.Msg { return msgOf(m.Update(press(tea.KeyEnter))) }

// TestKillConfirms: /kill asks first; only Close sends the request.
func TestKillConfirms(t *testing.T) {
	m := screen(80, 24, session("api", time.Minute, 0), session("web", time.Hour, 0))
	m.Update(press(tea.KeyDown)) // api
	typeText(m, "/kill")
	if got := enter(m); got != nil {
		t.Fatalf("/kill sent %#v before confirming", got)
	}
	if m.confirm == nil {
		t.Fatal("/kill did not ask")
	}
	if !strings.Contains(ansi.Strip(m.View().Content), "Kill session api") {
		t.Fatal("the popup does not name the session")
	}
	if got := msgOf(m.Update(press(tea.KeyEscape))); got != nil || m.confirm != nil {
		t.Fatalf("Esc: sent %#v, popup open %v; want nothing sent and the popup closed", got, m.confirm != nil)
	}
	typeText(m, "/kill web")
	enter(m)
	got := msgOf(m.Update(tea.KeyPressMsg(tea.Key{Code: 'y', Text: "y"})))
	send, ok := got.(SendMsg)
	if k, isKill := send.Msg.(*api.KillSession); !ok || !isKill || k.Session != "web" {
		t.Fatalf("y sent %#v, want KillSession{web}", got)
	}
}

func TestSlashCommands(t *testing.T) {
	sessions := []api.SessionInfo{session("api", time.Minute, 0), session("web", time.Hour, 0)}
	tests := []struct {
		name   string
		pick   bool // highlight api before typing
		typed  string
		want   tea.Msg
		dialog bool
		notice string // part of the notice, when the command is refused
	}{
		{"new with a name", false, "/new logs", OpenMsg{Session: "logs", Create: true}, false, ""},
		{"new without a name", false, "/new", nil, true, ""},
		{"new with an existing name attaches", false, "/new web", OpenMsg{Session: "web"}, false, ""},
		{"partial command runs the best match", false, "/ne", nil, true, ""},
		{"quit", false, "/quit", nil, false, ""},
		{"rename the highlighted session", true, "/rename backend", SendMsg{Msg: &api.RenameSession{Session: "api", Name: "backend"}}, false, ""},
		{"rename a named session", false, "/rename web front end", SendMsg{Msg: &api.RenameSession{Session: "web", Name: "front end"}}, false, ""},
		{"rename with nothing highlighted", false, "/rename backend", nil, false, "Select a session"},
		{"rename with no name asks for one", true, "/rename  ", nil, false, ""},
		{"rename with no session and no name", false, "/rename", nil, false, "Pick a session"},
		{"kill an unknown session", false, "/kill nope", nil, false, "No session named nope"},
		{"unknown command", false, "/xyz", nil, false, "Unknown command"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := screen(80, 24, sessions...)
			if tt.pick {
				m.Update(press(tea.KeyDown))
			}
			typeText(m, tt.typed)
			got := enter(m)
			if tt.dialog {
				if _, ok := got.(tea.BatchMsg); !ok || m.dialog == nil {
					t.Fatalf("Enter on %q: dialog %v, message %#v; want dialog and runtime request", tt.typed, m.dialog != nil, got)
				}
				return
			}
			if s, ok := got.(SendMsg); ok {
				w, _ := tt.want.(SendMsg)
				if r, ok := s.Msg.(*api.RenameSession); !ok || w.Msg == nil || *r != *w.Msg.(*api.RenameSession) {
					t.Fatalf("sent %#v, want %#v", s.Msg, w.Msg)
				}
				return
			}
			if got != tt.want {
				t.Fatalf("Enter on %q gave %#v, want %#v", tt.typed, got, tt.want)
			}
			if tt.notice != "" && !strings.Contains(m.notice, tt.notice) {
				t.Fatalf("notice %q, want it to say %q", m.notice, tt.notice)
			}
		})
	}
}

func TestSlashQuitAsksBeforeLeaving(t *testing.T) {
	m := screen(80, 24, session("api", time.Minute, 0))
	typeText(m, "/quit")
	if got := enter(m); got != nil || m.confirm == nil {
		t.Fatalf("/quit gave %#v, popup open %v; want a leave popup", got, m.confirm != nil)
	}
	if got := msgOf(m.Update(tea.KeyPressMsg(tea.Key{Code: 'y', Text: "y"}))); got != (QuitMsg{}) {
		t.Fatalf("y produced %#v, want QuitMsg", got)
	}
}

func TestTabCompletesTheCommand(t *testing.T) {
	m := screen(80, 24)
	typeText(m, "/ren")
	m.Update(press(tea.KeyTab))
	if m.input != "/rename " {
		t.Fatalf("input %q after Tab, want %q", m.input, "/rename ")
	}
	m = screen(80, 24)
	typeText(m, "/q")
	m.Update(press(tea.KeyDown))
	m.Update(press(tea.KeyTab))
	if m.input != "/quit" {
		t.Fatalf("Tab on a command with no argument: input %q, want /quit", m.input)
	}
}

func TestSessionsCommandShowsTheList(t *testing.T) {
	m := screen(80, 24, session("api", time.Minute, 0))
	typeText(m, "/sessions")
	if got := enter(m); got != nil {
		t.Fatalf("/sessions gave %#v", got)
	}
	if m.input != "" || m.selected != 0 {
		t.Fatalf("after /sessions: input %q, selected %d; want the list with the first session selected", m.input, m.selected)
	}
}

func TestHelpShowsCommandsAndKeys(t *testing.T) {
	m := screen(80, 24)
	typeText(m, "/help")
	enter(m)
	view := ansi.Strip(m.View().Content)
	for _, want := range []string{"/kill", "/rename", "Ctrl+b s", "Ctrl+b d"} {
		if !strings.Contains(view, want) {
			t.Errorf("help does not mention %s", want)
		}
	}
	m.Update(press(tea.KeyEscape))
	if m.help {
		t.Fatal("Esc did not close the help")
	}
}

// TestServerRefusalShows: a refused rename or kill shows the server's reason.
func TestServerRefusalShows(t *testing.T) {
	m := screen(80, 24)
	m.Update(&api.Error{Code: api.CodeCommandFailed, Message: "a session named web already exists"})
	if !strings.Contains(ansi.Strip(m.View().Content), "already exists") {
		t.Fatal("the refusal is not on screen")
	}
}

// TestEmptyListsSayWhy: a list with nothing to show draws a line that says
// why, in place of the rows.
func TestEmptyListsSayWhy(t *testing.T) {
	tests := []struct{ typed, want string }{
		{"/zzz", "No command matches. Type /help to see them all."},
		{"/", "No sessions yet. Type a name and press Enter."},
	}
	for _, tt := range tests {
		t.Run(tt.typed, func(t *testing.T) {
			m := screen(80, 24)
			typeText(m, tt.typed)
			if got := ansi.Strip(m.View().Content); !strings.Contains(got, tt.want) {
				t.Fatalf("want %q:\n%s", tt.want, got)
			}
		})
	}
}

func TestCommandsGolden80x24(t *testing.T)  { goldenTyped(t, 80, 24, "/") }
func TestCommandsGolden120x40(t *testing.T) { goldenTyped(t, 120, 40, "/re") }
func TestHelpGolden80x24(t *testing.T)      { goldenTyped(t, 80, 24, "/help\r") }
func TestKillGolden80x24(t *testing.T)      { goldenTyped(t, 80, 24, "/kill api\r") }

// goldenTyped types typed on a home page with two sessions, where "\r" is
// Enter and "↓" is Down, and compares the view with its golden file.
func goldenTyped(t *testing.T, cols, rows int, typed string) {
	m := screen(cols, rows, session("api", time.Minute, 1), session("web", time.Hour, 0))
	for _, r := range typed {
		switch r {
		case '\r':
			m.Update(press(tea.KeyEnter))
			continue
		case '↓':
			m.Update(press(tea.KeyDown))
			continue
		}
		typeText(m, string(r))
	}
	golden.RequireEqual(t, m.View().Content)
}

// TestBadNamesAreRefused: a session name with a control character, or a
// long one, never reaches the server from the home page.
func TestBadNamesAreRefused(t *testing.T) {
	for _, typed := range []string{"/new " + strings.Repeat("a", api.MaxSessionName+1), strings.Repeat("b", api.MaxSessionName+1), "x/y", "help", "-x"} {
		m := screen(80, 24)
		typeText(m, typed)
		if got := enter(m); got != nil {
			t.Errorf("Enter on %.12q… gave %#v, want a refusal", typed, got)
		}
		if typed == "x/y" || typed == "help" || typed == "-x" {
			if !strings.HasPrefix(m.notice, "Cannot use this session name:") {
				t.Errorf("notice %q, want name refusal prefix", m.notice)
			}
		} else if !strings.Contains(m.notice, "longer than") {
			t.Errorf("notice %q, want the reason", m.notice)
		}
	}
	m := screen(80, 24, session("0", time.Minute, 0))
	typeText(m, "/rename 0 x/y")
	if got := enter(m); got != nil || !strings.HasPrefix(m.notice, "/rename:") {
		t.Fatalf("rename to x/y produced command %#v and notice %q", got, m.notice)
	}
}

// TestSlashWithAltGr: on Windows, AltGr arrives as Ctrl+Alt with the text
// set. A "/" typed that way must still start a command (#84).
func TestSlashWithAltGr(t *testing.T) {
	m := screen(80, 24, session("0", time.Minute, 0))
	m.Update(tea.KeyPressMsg(tea.Key{Code: '/', Text: "/", Mod: tea.ModCtrl | tea.ModAlt}))
	typeText(m, "rename 0 test")
	got := enter(m)
	s, ok := got.(SendMsg)
	if !ok {
		t.Fatalf("Enter gave %#v, want a rename", got)
	}
	if r, ok := s.Msg.(*api.RenameSession); !ok || *r != (api.RenameSession{Session: "0", Name: "test"}) {
		t.Fatalf("sent %#v, want rename 0 to test", s.Msg)
	}
}

// TestCtrlAndAltShortcutsTypeNothing: a shortcut with only Ctrl or only Alt
// is not text, even when the terminal reports text for it.
func TestCtrlAndAltShortcutsTypeNothing(t *testing.T) {
	for _, k := range []tea.Key{
		{Code: 'a', Mod: tea.ModCtrl},
		{Code: 'x', Text: "x", Mod: tea.ModAlt},
		{Code: 'x', Text: "x", Mod: tea.ModCtrl},
	} {
		m := screen(80, 24)
		m.Update(tea.KeyPressMsg(k))
		if m.input != "" {
			t.Errorf("%v typed %q, want nothing", k, m.input)
		}
	}
}
