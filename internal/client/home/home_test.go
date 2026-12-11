package home

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

var now = time.Date(2026, 10, 15, 14, 2, 0, 0, time.UTC)

func screen(cols, rows int, sessions ...api.SessionInfo) *Model {
	m := New("v0.1.0", theme.Default())
	m.now = func() time.Time { return now }
	m.SetSize(cols, rows)
	m.Update(&api.SessionList{Sessions: sessions})
	return m
}

func session(name string, ago time.Duration, attached int) api.SessionInfo {
	return api.SessionInfo{Name: name, Windows: 1, Attached: attached, State: api.StateRunning, LastUsed: now.Add(-ago)}
}

func typeText(m *Model, s string) {
	for _, r := range s {
		m.Update(tea.KeyPressMsg(tea.Key{Code: r, Text: string(r)}))
	}
}

func press(code rune) tea.KeyPressMsg { return tea.KeyPressMsg(tea.Key{Code: code}) }

// open runs cmd and returns the OpenMsg it produces.
func open(t *testing.T, cmd tea.Cmd) OpenMsg {
	t.Helper()
	if cmd == nil {
		t.Fatal("no command")
	}
	o, ok := cmd().(OpenMsg)
	if !ok {
		t.Fatalf("command produced %T, want OpenMsg", cmd())
	}
	return o
}

func TestEnterAttachesOrCreates(t *testing.T) {
	tests := []struct {
		name  string
		typed string
		want  OpenMsg
	}{
		{"existing session attaches", "api", OpenMsg{Session: "api"}},
		{"new name creates", "logs", OpenMsg{Session: "logs", Create: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := screen(80, 24, session("api", time.Minute, 1), session("dotfiles", time.Hour, 0))
			typeText(m, tt.typed)
			if got := open(t, m.Update(press(tea.KeyEnter))); got != tt.want {
				t.Fatalf("Enter after %q opened %+v, want %+v", tt.typed, got, tt.want)
			}
		})
	}
	m := screen(80, 24, session("api", time.Minute, 1))
	if cmd := m.Update(press(tea.KeyEnter)); cmd == nil || m.dialog == nil {
		t.Fatalf("empty Enter: dialog %v, cmd %v; want dialog open and runtime request", m.dialog != nil, cmd)
	}
}

func TestArrowsSelectASession(t *testing.T) {
	m := screen(80, 24, session("old", 48*time.Hour, 0), session("new", time.Minute, 0))
	m.Update(press(tea.KeyDown)) // the most recent session is listed first
	if got := open(t, m.Update(press(tea.KeyEnter))); got != (OpenMsg{Session: "new"}) {
		t.Fatalf("Down then Enter opened %+v, want the most recent session", got)
	}
	m = screen(80, 24, session("old", 48*time.Hour, 0), session("new", time.Minute, 0))
	m.Update(press(tea.KeyDown))
	m.Update(press(tea.KeyDown))
	if got := open(t, m.Update(press(tea.KeyEnter))); got != (OpenMsg{Session: "old"}) {
		t.Fatalf("Down twice then Enter opened %+v, want old", got)
	}
}

func TestHomeStartNotice(t *testing.T) {
	const notice = "Snow could not read the current folder. New sessions start in your home folder."
	m := screen(120, 40)
	m.SetNotice(notice)
	if m.notice != notice {
		t.Fatalf("home notice = %q, want %q", m.notice, notice)
	}
	if view := ansi.Strip(m.View().Content); !strings.Contains(view, "Snow could not read the current folder.") {
		t.Fatalf("home page does not show startup notice:\n%s", view)
	}
}

func TestTypingFiltersTheList(t *testing.T) {
	m := screen(80, 24, session("api-server", time.Minute, 0), session("dotfiles", time.Hour, 0))
	typeText(m, "dot")
	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, "dotfiles") || strings.Contains(view, "api-server") {
		t.Fatalf("after typing dot the list shows:\n%s", view)
	}
	m.Update(press(tea.KeyBackspace))
	m.Update(press(tea.KeyBackspace))
	m.Update(press(tea.KeyBackspace))
	if view := ansi.Strip(m.View().Content); !strings.Contains(view, "api-server") {
		t.Fatalf("after clearing the input the list shows:\n%s", view)
	}
}

func TestFilterWithNoMatch(t *testing.T) {
	m := screen(80, 24, session("api", time.Minute, 0), session("web", time.Hour, 0))
	typeText(m, "zzz")
	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, `No session matches "zzz"`) || strings.Contains(view, "No sessions yet") {
		t.Fatalf("no-match filter message is wrong:\n%s", view)
	}
}

func TestListShowsMoreMarker(t *testing.T) {
	var sessions []api.SessionInfo
	for i := range 14 {
		sessions = append(sessions, session(fmt.Sprintf("s%02d", i), time.Duration(i+1)*time.Minute, 0))
	}
	m := screen(80, 24, sessions...)
	view := ansi.Strip(m.View().Content)
	marker := fmt.Sprintf("... %d more", len(m.shown())-m.layout().list.count)
	if marker != "... 4 more" || !strings.Contains(view, marker) {
		t.Fatalf("initial list has no count marker:\n%s", view)
	}
	for range 14 {
		m.Update(press(tea.KeyDown))
	}
	view = ansi.Strip(m.View().Content)
	marker = fmt.Sprintf("... %d more", len(m.shown())-m.layout().list.count)
	if !strings.Contains(view, marker) || !strings.Contains(view, "s13") {
		t.Fatalf("scrolled list has no count marker:\n%s", view)
	}
}

func TestEnterHintNamesChoice(t *testing.T) {
	tests := []struct {
		typed     string
		selectRow bool
		want      string
	}{
		{"", false, "enter new session"},
		{"api", false, "enter open api"},
		{"s1", false, "enter create s1"},
		{"", true, "enter open api"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			m := screen(120, 40, session("api", time.Minute, 0), session("s10", time.Hour, 0))
			typeText(m, tt.typed)
			if tt.selectRow {
				m.Update(press(tea.KeyDown))
			}
			view := ansi.Strip(m.View().Content)
			if !strings.Contains(view, tt.want) {
				t.Fatalf("hint does not contain %q:\n%s", tt.want, view)
			}
		})
	}
}

func TestEscapeAsksBeforeLeaving(t *testing.T) {
	m := screen(80, 24)
	typeText(m, "x")
	if cmd := m.Update(press(tea.KeyEscape)); cmd != nil {
		t.Fatal("Esc with text should only clear it")
	}
	cmd := m.Update(press(tea.KeyEscape))
	if cmd != nil || m.confirm == nil {
		t.Fatalf("Esc on an empty input: cmd %v, popup %v; want a leave popup", cmd, m.confirm != nil)
	}
	if got := msgOf(m.Update(tea.KeyPressMsg(tea.Key{Code: 'y', Text: "y"}))); got != (QuitMsg{}) {
		t.Fatalf("y produced %#v, want QuitMsg", got)
	}
}

func TestClickOpensASession(t *testing.T) {
	m := screen(80, 24, session("api", time.Minute, 1), session("dotfiles", time.Hour, 0))
	view := ansi.Strip(m.View().Content)
	var y, x int
	for i, row := range strings.Split(view, "\n") {
		if c := strings.Index(row, "dotfiles"); c >= 0 {
			y, x = i, c
		}
	}
	cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if got := open(t, cmd); got != (OpenMsg{Session: "dotfiles"}) {
		t.Fatalf("click opened %+v, want dotfiles", got)
	}
}

func goldenWith(t *testing.T, cols, rows, n int) {
	var sessions []api.SessionInfo
	names := []string{"api-server", "dotfiles", "snow"}
	for i := range n {
		name := fmt.Sprintf("session-%02d", i)
		if i < len(names) {
			name = names[i]
		}
		sessions = append(sessions, session(name, time.Duration(i*i+1)*17*time.Minute, i%2))
	}
	golden.RequireEqual(t, screen(cols, rows, sessions...).View().Content)
}

func TestHomeNoSessions80x24(t *testing.T) { goldenWith(t, 80, 24, 0) }
func TestHomeFilterNoMatch80x24(t *testing.T) {
	m := screen(80, 24, session("api", time.Minute, 0), session("web", time.Hour, 0))
	typeText(m, "zzz")
	golden.RequireEqual(t, m.View().Content)
}
func TestHomeNoSessions120x40(t *testing.T)     { goldenWith(t, 120, 40, 0) }
func TestHomeThreeSessions80x24(t *testing.T)   { goldenWith(t, 80, 24, 3) }
func TestHomeThreeSessions120x40(t *testing.T)  { goldenWith(t, 120, 40, 3) }
func TestHomeTwentySessions80x24(t *testing.T)  { goldenWith(t, 80, 24, 20) }
func TestHomeTwentySessions120x40(t *testing.T) { goldenWith(t, 120, 40, 20) }

// TestSelectionFollowsTheSession: a new list re-sorts by last use; the
// highlight stays on the same session, not the same row.
func TestSelectionFollowsTheSession(t *testing.T) {
	m := screen(80, 24, session("api", time.Minute, 0), session("web", time.Hour, 0))
	m.Update(press(tea.KeyDown)) // api, the first row
	m.Update(&api.SessionList{Sessions: []api.SessionInfo{session("api", time.Hour, 0), session("web", time.Second, 1)}})
	if got := open(t, m.Update(press(tea.KeyEnter))); got.Session != "api" {
		t.Fatalf("Enter opened %q after the list changed order, want api", got.Session)
	}
	m.Update(&api.SessionList{Sessions: []api.SessionInfo{session("web", time.Second, 1)}})
	if m.selected != -1 {
		t.Fatalf("selected %d after api ended, want none", m.selected)
	}
}

// TestClickOnANarrowScreen: below the wordmark's width the page draws no
// wordmark, so the click map must not keep room for it.
func TestClickOnANarrowScreen(t *testing.T) {
	m := screen(30, 40, session("alpha", time.Minute, 0))
	row := -1
	for i, l := range strings.Split(ansi.Strip(m.View().Content), "\n") {
		if strings.Contains(l, "alpha") {
			row = i
		}
	}
	if row < 0 {
		t.Fatal("alpha is not on screen")
	}
	if got := open(t, m.Update(tea.MouseClickMsg{X: 10, Y: row, Button: tea.MouseLeft})); got.Session != "alpha" {
		t.Fatalf("click opened %+v, want alpha", got)
	}
}

// TestHomeTinyScreens: every size draws exactly rows lines of cols cells,
// with commands, help, and the kill popup open, a wide session name, and
// the Get started list with and without a highlighted row.
func TestHomeTinyScreens(t *testing.T) {
	states := map[string]func(*Model){
		"list":     func(*Model) {},
		"commands": func(m *Model) { typeText(m, "/") },
		"help":     func(m *Model) { typeText(m, "/help"); m.Update(press(tea.KeyEnter)) },
		"kill":     func(m *Model) { typeText(m, "/kill 漢字のセッション"); m.Update(press(tea.KeyEnter)) },
		"broken": func(m *Model) {
			note := "/home/u/.snow/sessions/漢字.json cannot be read; moved to /home/u/.snow/sessions/broken/漢字-20261008T091400.json"
			m.Update(&api.SessionList{Sessions: m.sessions, Notes: []string{note, note, note, note, note}})
		},
		"get started": func(m *Model) { m.Update(&api.SessionList{}) },
		"get started saved": func(m *Model) {
			m.Update(&api.SessionList{Sessions: []api.SessionInfo{saved("漢字のセッション", time.Minute), saved("api", time.Hour)}})
		},
		"get started row": func(m *Model) {
			m.Update(&api.SessionList{Sessions: []api.SessionInfo{saved("漢字のセッション", time.Minute), saved("api", time.Hour)}})
			for range 3 {
				m.Update(press(tea.KeyDown))
			}
		},
		"get started session": func(m *Model) {
			m.Update(&api.SessionList{Sessions: []api.SessionInfo{saved("漢字のセッション", time.Minute), saved("api", time.Hour)}})
			for range 5 {
				m.Update(press(tea.KeyDown))
			}
		},
	}
	for name, setup := range states {
		for cols := 1; cols <= 100; cols += 3 {
			for rows := 1; rows <= 45; rows += 4 {
				m := screen(cols, rows, session("漢字のセッション", time.Minute, 0), session("api", time.Hour, 1))
				setup(m)
				lines := strings.Split(m.View().Content, "\n")
				if len(lines) != rows {
					t.Fatalf("%s at %dx%d: %d lines", name, cols, rows, len(lines))
				}
				for i, l := range lines {
					if w := ansi.StringWidth(l); w != cols {
						t.Fatalf("%s at %dx%d: line %d is %d cells", name, cols, rows, i, w)
					}
				}
			}
		}
	}
}

// TestBrokenSnapshotsShow: each file the server moved aside gets a line on
// the home page with its path.
func TestBrokenSnapshotsShow(t *testing.T) {
	m := screen(120, 40, session("api", time.Minute, 0))
	m.Update(&api.SessionList{Sessions: []api.SessionInfo{session("api", time.Minute, 0)},
		Notes: []string{"/home/u/.snow/sessions/bad.json moved to /home/u/.snow/sessions/broken/bad-20261008T091400.json"}})
	if !strings.Contains(ansi.Strip(m.View().Content), "broken/bad-20261008T091400.json") {
		t.Fatal("the broken file is not on the home page")
	}
}

func TestBrokenNoteKeepsReason(t *testing.T) {
	m := brokenNote(80, 24)
	view := ansi.Strip(m.View().Content)
	for _, want := range []string{"bad.json", "unexpected", "input", "broken/alpha-20261118T233003.json"} {
		if !strings.Contains(view, want) {
			t.Fatalf("broken note does not keep %q:\n%s", want, view)
		}
	}
}

func TestBrokenNoteGolden80x24(t *testing.T) {
	golden.RequireEqual(t, brokenNote(80, 24).View().Content)
}
func TestBrokenNoteGolden120x40(t *testing.T) {
	golden.RequireEqual(t, brokenNote(120, 40).View().Content)
}

func brokenNote(cols, rows int) *Model {
	m := screen(cols, rows, session("api", time.Minute, 0))
	m.Update(&api.SessionList{Sessions: m.sessions, Notes: []string{
		"bad.json: unexpected end of JSON input; broken/alpha-20261118T233003.json",
	}})
	return m
}

// TestHomeSavedSessions: sessions restored from disk on open are marked
// saved beside the running ones.
func TestHomeSavedSessions80x24(t *testing.T)  { goldenSaved(t, 80, 24) }
func TestHomeSavedSessions120x40(t *testing.T) { goldenSaved(t, 120, 40) }

func goldenSaved(t *testing.T, cols, rows int) {
	saved := session("dotfiles", 26*time.Hour, 0)
	saved.State = api.StateSaved
	m := screen(cols, rows, session("api", time.Minute, 1), saved, session("snow", time.Hour, 0))
	golden.RequireEqual(t, m.View().Content)
}

// TestEnterOnASavedSessionOpensIt: a saved session opens by its name; the
// server restores it, so the page does not ask to create it. With no
// session running, Down passes the Get started rows to reach it.
func TestEnterOnASavedSessionOpensIt(t *testing.T) {
	saved := session("dotfiles", 26*time.Hour, 0)
	saved.State = api.StateSaved
	m := screen(80, 24, saved)
	for range len(m.starters()) + 1 {
		m.Update(press(tea.KeyDown))
	}
	if got := open(t, m.Update(press(tea.KeyEnter))); got != (OpenMsg{Session: "dotfiles"}) {
		t.Fatalf("Enter gave %+v, want to open dotfiles", got)
	}
}
