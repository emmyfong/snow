package home

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/pkg/api"
)

// saved returns a session restored from disk, not running.
func saved(name string, ago time.Duration) api.SessionInfo {
	s := session(name, ago, 0)
	s.State = api.StateSaved
	return s
}

var starterLabels = []string{"Connect an agent", "Start a session", "Resume saved work"}

// TestGetStartedShowsWithoutRunningSession: the list shows while no session
// runs, with saved sessions below it, and hides once one runs.
func TestGetStartedShowsWithoutRunningSession(t *testing.T) {
	tests := []struct {
		name     string
		sessions []api.SessionInfo
		shown    bool
		below    string // a session name that shows under the list
	}{
		{"no session", nil, true, ""},
		{"saved only", []api.SessionInfo{saved("dotfiles", 26*time.Hour)}, true, "dotfiles"},
		{"one running", []api.SessionInfo{saved("dotfiles", 26*time.Hour), session("api", time.Minute, 1)}, false, "api"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ansi.Strip(screen(80, 24, tt.sessions...).View().Content)
			for _, label := range append([]string{"Get started"}, starterLabels...) {
				if strings.Contains(got, label) != tt.shown {
					t.Fatalf("%q shown = %v, want %v:\n%s", label, !tt.shown, tt.shown, got)
				}
			}
			if strings.Contains(got, "No sessions yet.") {
				t.Fatalf("the empty-state line shows:\n%s", got)
			}
			if tt.below == "" {
				return
			}
			at := strings.Index(got, tt.below)
			if at < 0 {
				t.Fatalf("%q is not on the page:\n%s", tt.below, got)
			}
			if tt.shown && at < strings.Index(got, "Resume saved work") {
				t.Fatalf("%q shows above the list:\n%s", tt.below, got)
			}
		})
	}
}

func manySavedSessions(n int) []api.SessionInfo {
	sessions := make([]api.SessionInfo, n)
	for i := range sessions {
		sessions[i] = saved(fmt.Sprintf("saved-%02d", i), time.Duration(i+1)*time.Minute)
	}
	return sessions
}

func TestGetStartedListShowsOverflowCount(t *testing.T) {
	m := screen(80, 24, manySavedSessions(14)...)
	p := m.layout()
	view := ansi.Strip(m.View().Content)
	marker := fmt.Sprintf("... %d more", len(m.shown())-p.list.count)
	if p.list.count >= len(m.shown()) || !strings.Contains(view, marker) {
		t.Fatalf("saved session overflow is not counted (want %q):\n%s", marker, view)
	}
}

func TestGetStartedFilterNoMatchKeepsSessionsBand(t *testing.T) {
	m := screen(80, 24, manySavedSessions(14)...)
	typeText(m, "missing")
	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, "Sessions") || !strings.Contains(view, `No session matches "missing"`) {
		t.Fatalf("filtered sessions band or no-match message is missing:\n%s", view)
	}
}

func TestGetStartedManySessionsGolden80x24(t *testing.T)  { getStartedManyGolden(t, 80, 24) }
func TestGetStartedManySessionsGolden120x40(t *testing.T) { getStartedManyGolden(t, 120, 40) }

func getStartedManyGolden(t *testing.T, cols, rows int) {
	m := screen(cols, rows, manySavedSessions(14)...)
	golden.RequireEqual(t, m.View().Content)
}

func TestGetStartedFilterNoMatchGolden80x24(t *testing.T)  { getStartedNoMatchGolden(t, 80, 24) }
func TestGetStartedFilterNoMatchGolden120x40(t *testing.T) { getStartedNoMatchGolden(t, 120, 40) }

func getStartedNoMatchGolden(t *testing.T, cols, rows int) {
	m := screen(cols, rows, manySavedSessions(14)...)
	typeText(m, "missing")
	golden.RequireEqual(t, m.View().Content)
}

// TestGetStartedKeysSelectRow: the arrows walk the rows and then the saved
// sessions in one order, and Enter runs the highlighted row.
func TestGetStartedKeysSelectRow(t *testing.T) {
	t.Run("connect", func(t *testing.T) {
		m := screen(80, 24)
		m.Update(press(tea.KeyDown))
		if got := open(t, m.Update(press(tea.KeyEnter))); got != (OpenMsg{Create: true, Login: true}) {
			t.Fatalf("Connect gave %#v, want a new session that opens the login picker", got)
		}
	})
	t.Run("resume", func(t *testing.T) {
		m := screen(80, 24, saved("dotfiles", 26*time.Hour))
		for range 3 {
			m.Update(press(tea.KeyDown))
		}
		if cmd := m.Update(press(tea.KeyEnter)); cmd != nil {
			t.Fatalf("Resume gave %T, want nil", cmd())
		}
		if got := open(t, m.Update(press(tea.KeyEnter))); got != (OpenMsg{Session: "dotfiles"}) {
			t.Fatalf("Enter after Resume gave %#v, want the saved session", got)
		}
	})
	t.Run("order", func(t *testing.T) {
		m := screen(80, 24, saved("dotfiles", 26*time.Hour), saved("notes", 30*time.Hour))
		type spot struct{ start, selected int }
		steps := []struct {
			key  rune
			want spot
		}{
			{tea.KeyUp, spot{-1, -1}},
			{tea.KeyDown, spot{0, -1}},
			{tea.KeyDown, spot{1, -1}},
			{tea.KeyDown, spot{2, -1}},
			{tea.KeyDown, spot{-1, 0}},
			{tea.KeyDown, spot{-1, 1}},
			{tea.KeyDown, spot{-1, 1}},
			{tea.KeyUp, spot{-1, 0}},
			{tea.KeyUp, spot{2, -1}},
			{tea.KeyUp, spot{1, -1}},
			{tea.KeyUp, spot{0, -1}},
			{tea.KeyUp, spot{-1, -1}},
		}
		for i, s := range steps {
			m.Update(press(s.key))
			if got := (spot{m.start, m.selected}); got != s.want {
				t.Fatalf("step %d: row %d, session %d; want row %d, session %d", i, got.start, got.selected, s.want.start, s.want.selected)
			}
		}
	})
	t.Run("last row without sessions", func(t *testing.T) {
		m := screen(80, 24)
		for range 5 {
			m.Update(press(tea.KeyDown))
		}
		if m.start != 2 || m.selected != -1 {
			t.Fatalf("row %d, session %d; want the last row", m.start, m.selected)
		}
	})
}

// TestGetStartedClick: a left click on a row runs it; a click elsewhere
// does nothing.
func TestGetStartedClick(t *testing.T) {
	t.Run("connect", func(t *testing.T) {
		m := screen(80, 24)
		if got := clickHomeLabel(t, m, "Connect an agent"); got != (OpenMsg{Create: true, Login: true}) {
			t.Fatalf("Connect gave %#v, want a new session that opens the login picker", got)
		}
	})
	t.Run("start", func(t *testing.T) {
		m := screen(80, 24)
		got := clickHomeLabel(t, m, "Start a session")
		if _, ok := got.(tea.BatchMsg); !ok || m.dialog == nil {
			t.Fatalf("Start gave %#v and dialog %v, want the new-session dialog", got, m.dialog != nil)
		}
	})
	t.Run("resume", func(t *testing.T) {
		m := screen(80, 24, saved("dotfiles", 26*time.Hour))
		if got := clickHomeLabel(t, m, "Resume saved work"); got != nil {
			t.Fatalf("Resume gave %#v, want nil", got)
		}
		if m.selected != 0 || m.start != -1 {
			t.Fatalf("row %d, session %d; want the saved session selected", m.start, m.selected)
		}
	})
	t.Run("empty area", func(t *testing.T) {
		m := screen(80, 24)
		for y := range 24 {
			row := strings.Split(ansi.Strip(m.View().Content), "\n")[y]
			if strings.TrimSpace(row) != "" {
				continue
			}
			if cmd := m.Update(tea.MouseClickMsg{X: 1, Y: y, Button: tea.MouseLeft}); cmd != nil {
				t.Fatalf("a click on blank row %d gave %T", y, cmd())
			}
			if m.start != -1 || m.dialog != nil {
				t.Fatalf("a click on blank row %d changed the page", y)
			}
		}
	})
}

// TestGetStartedEscapeClearsRow: Escape clears the highlighted row first;
// the next Escape asks before leaving, as on an empty page.
func TestGetStartedEscapeClearsRow(t *testing.T) {
	m := screen(80, 24)
	m.Update(press(tea.KeyDown))
	if cmd := m.Update(press(tea.KeyEscape)); cmd != nil || m.start != -1 || m.confirm != nil {
		t.Fatalf("first Escape: row %d, popup %v; want the row cleared and no popup", m.start, m.confirm != nil)
	}
	m.Update(press(tea.KeyEscape))
	if m.confirm == nil {
		t.Fatal("second Escape did not ask before leaving")
	}
}

// TestGetStartedResumeWithNoSaved: Resume with nothing saved says so and
// selects nothing.
func TestGetStartedResumeWithNoSaved(t *testing.T) {
	m := screen(80, 24)
	for range 3 {
		m.Update(press(tea.KeyDown))
	}
	if cmd := m.Update(press(tea.KeyEnter)); cmd != nil {
		t.Fatalf("Resume gave %T, want nil", cmd())
	}
	if m.start != -1 || m.selected != -1 {
		t.Fatalf("row %d, session %d; want nothing selected", m.start, m.selected)
	}
	if got := ansi.Strip(m.View().Content); !strings.Contains(got, "No saved sessions yet.") {
		t.Fatalf("the page does not say there is nothing saved:\n%s", got)
	}
}

// TestGetStartedHints: a highlighted row changes the key hints to the
// row's keys.
func TestGetStartedHints(t *testing.T) {
	m := screen(80, 24)
	m.Update(press(tea.KeyDown))
	if got := ansi.Strip(m.View().Content); !strings.Contains(got, "esc clear") {
		t.Fatalf("the hints do not show esc clear:\n%s", got)
	}
}

func TestGetStartedGolden80x24(t *testing.T)  { getStartedGolden(t, 80, 24) }
func TestGetStartedGolden120x40(t *testing.T) { getStartedGolden(t, 120, 40) }

func getStartedGolden(t *testing.T, cols, rows int) {
	m := screen(cols, rows, saved("dotfiles", 26*time.Hour))
	golden.RequireEqual(t, m.View().Content)
}
