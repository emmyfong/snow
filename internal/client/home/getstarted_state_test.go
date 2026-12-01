package home

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

// highlight is the row label or session name the page highlights, or "".
func highlight(m *Model) string {
	switch {
	case m.start >= 0:
		return starterLabels[m.start]
	case m.selected >= 0:
		return m.shown()[m.selected].Name
	}
	return ""
}

// drawsHighlighted reports whether the screen draws name as the highlighted
// row of a list.
func drawsHighlighted(m *Model, name string) bool {
	for _, line := range strings.Split(ansi.Strip(m.View().Content), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), m.theme.Glyphs.Pointer); ok && strings.HasPrefix(rest, name) {
			return true
		}
	}
	return false
}

// TestGetStartedShortScreens: on a short screen the highlighted row or
// session is always on screen, and Enter opens only a session the screen
// shows. The rows scroll when they do not all fit; a session that has no
// line is never highlighted.
func TestGetStartedShortScreens(t *testing.T) {
	two := []api.SessionInfo{saved("alpha", time.Hour), saved("beta", 2*time.Hour)}
	for rows := 6; rows <= 14; rows++ {
		for _, sessions := range [][]api.SessionInfo{nil, two} {
			for downs := 1; downs <= 6; downs++ {
				t.Run(fmt.Sprintf("80x%d/%d saved/%d down", rows, len(sessions), downs), func(t *testing.T) {
					m := screen(80, rows, sessions...)
					for range downs {
						m.Update(press(tea.KeyDown))
					}
					want := highlight(m)
					if want == "" || !drawsHighlighted(m, want) {
						t.Fatalf("highlight %q is not on screen:\n%s", want, ansi.Strip(m.View().Content))
					}
					got := enter(m)
					if o, ok := got.(OpenMsg); ok && o.Session != "" && o.Session != want {
						t.Fatalf("Enter opened %q; the screen highlights %q", o.Session, want)
					}
					if now := highlight(m); now != "" && !drawsHighlighted(m, now) {
						t.Fatalf("after Enter, highlight %q is not on screen:\n%s", now, ansi.Strip(m.View().Content))
					}
					if want == starterLabels[2] && len(sessions) > 0 && !m.sessionsFit() {
						if got := ansi.Strip(m.View().Content); !strings.Contains(got, "Make the window taller to see saved sessions.") {
							t.Fatalf("Resume does not say why no session shows:\n%s", got)
						}
					}
				})
			}
		}
	}
	// A session highlighted on a taller screen loses its line when the
	// screen shrinks, or when notes take the room.
	shrink := []struct {
		name   string
		change func(m *Model)
	}{
		{"resize", func(m *Model) { m.SetSize(80, 10) }},
		{"notes", func(m *Model) { m.Update(&api.SessionList{Sessions: two, Notes: []string{"a", "b", "c"}}) }},
	}
	for _, tt := range shrink {
		t.Run(tt.name, func(t *testing.T) {
			m := screen(80, 14, two...)
			for range 4 {
				m.Update(press(tea.KeyDown))
			}
			if !drawsHighlighted(m, "alpha") {
				t.Fatalf("alpha is not highlighted before the change:\n%s", ansi.Strip(m.View().Content))
			}
			tt.change(m)
			if now := highlight(m); now != "" && !drawsHighlighted(m, now) {
				t.Fatalf("highlight %q is not on screen:\n%s", now, ansi.Strip(m.View().Content))
			}
		})
	}
}

// TestGetStartedStateRules: the rows hide behind a command, the theme list,
// and the rename prompt, and a highlighted row does not outlive a change of
// the input or of the session list.
func TestGetStartedStateRules(t *testing.T) {
	dotfiles, notes := saved("dotfiles", 26*time.Hour), saved("notes", 30*time.Hour)
	overlays := []struct {
		name  string
		open  func(m *Model)
		shows string // text the overlay draws
	}{
		{"command", func(m *Model) { typeText(m, "/") }, "/theme"},
		{"theme list", func(m *Model) { typeText(m, "/theme"); enter(m) }, theme.Builtin()[1].Name},
		{"rename", func(m *Model) {
			typeText(m, "/rename")
			m.Update(press(tea.KeyDown))
			enter(m)
		}, "New name for dotfiles: dotfiles"},
	}
	for _, tt := range overlays {
		t.Run(tt.name, func(t *testing.T) {
			m := screen(80, 24, dotfiles)
			tt.open(m)
			m.Update(press(tea.KeyDown))
			got := ansi.Strip(m.View().Content)
			if !strings.Contains(got, tt.shows) || strings.Contains(got, "Get started") {
				t.Fatalf("want %q and no Get started list:\n%s", tt.shows, got)
			}
			if m.start != -1 {
				t.Fatalf("Down highlighted row %d behind the %s", m.start, tt.name)
			}
		})
	}
	t.Run("typing clears the row", func(t *testing.T) {
		m := screen(80, 24, dotfiles)
		m.Update(press(tea.KeyDown))
		typeText(m, "foo")
		if got := open(t, m.Update(press(tea.KeyEnter))); got != (OpenMsg{Session: "foo", Create: true}) {
			t.Fatalf("Enter gave %#v, want a new session named foo", got)
		}
	})
	t.Run("rows come before a filter's sessions", func(t *testing.T) {
		m := screen(80, 24, dotfiles, notes)
		typeText(m, "dot")
		m.Update(press(tea.KeyDown))
		if m.start != 0 {
			t.Fatalf("Down with a filter: row %d, session %d; want Connect", m.start, m.selected)
		}
		for range 3 {
			m.Update(press(tea.KeyDown))
		}
		if got := open(t, m.Update(press(tea.KeyEnter))); got != (OpenMsg{Session: "dotfiles"}) {
			t.Fatalf("Enter gave %#v, want dotfiles", got)
		}
	})
	t.Run("a running session clears the row", func(t *testing.T) {
		m := screen(80, 24, dotfiles)
		m.Update(press(tea.KeyDown))
		m.Update(&api.SessionList{Sessions: []api.SessionInfo{dotfiles, session("api", time.Minute, 1)}})
		m.Update(&api.SessionList{Sessions: []api.SessionInfo{dotfiles}})
		for _, label := range starterLabels {
			if drawsHighlighted(m, label) {
				t.Fatalf("%q is still highlighted:\n%s", label, ansi.Strip(m.View().Content))
			}
		}
		// Enter on a page with no highlight opens the new-session dialog.
		if got, ok := msgOf(m.Update(press(tea.KeyEnter))).(OpenMsg); ok {
			t.Fatalf("Enter gave %#v, want the new-session dialog", got)
		}
	})
}
