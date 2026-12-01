package home

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

// firstRunScreen is the home page a new user sees: the default theme and an
// empty session list.
func firstRunScreen(cols, rows int) *Model {
	m := New("v0.1.0", theme.Default())
	m.SetSize(cols, rows)
	m.Update(&api.SessionList{})
	return m
}

// TestFirstRunWalkthrough: from a fresh home page, each Get started row runs
// by the arrow keys and Enter, and by a left click on its label, with the
// same result on both paths. The walk sends no other key, so no row needs a
// shortcut.
func TestFirstRunWalkthrough(t *testing.T) {
	paths := []struct {
		name  string
		reach func(t *testing.T, m *Model, n int, label string) tea.Msg
	}{
		{"keys", func(_ *testing.T, m *Model, n int, _ string) tea.Msg {
			for range n + 1 {
				m.Update(press(tea.KeyDown))
			}
			return msgOf(m.Update(press(tea.KeyEnter)))
		}},
		{"mouse", func(t *testing.T, m *Model, _ int, label string) tea.Msg {
			return clickHomeLabel(t, m, label)
		}},
	}
	rows := []struct {
		label    string
		sessions []api.SessionInfo
		check    func(t *testing.T, m *Model, got tea.Msg)
	}{
		{"Connect an agent", nil, func(t *testing.T, _ *Model, got tea.Msg) {
			if got != (OpenMsg{Create: true, Login: true}) {
				t.Fatalf("got %#v, want a new session that opens the login picker", got)
			}
		}},
		{"Start a session", nil, func(t *testing.T, m *Model, _ tea.Msg) {
			if view := ansi.Strip(m.View().Content); !strings.Contains(view, "New session") {
				t.Fatalf("the new-session dialog is not shown:\n%s", view)
			}
		}},
		{"Resume saved work", []api.SessionInfo{saved("dotfiles", 26*time.Hour)}, func(t *testing.T, m *Model, got tea.Msg) {
			if got != nil {
				t.Fatalf("got %#v, want the saved session selected and nothing sent", got)
			}
			if next := msgOf(m.Update(press(tea.KeyEnter))); next != (OpenMsg{Session: "dotfiles"}) {
				t.Fatalf("Enter after Resume gave %#v, want the saved session", next)
			}
		}},
	}
	for n, row := range rows {
		for _, path := range paths {
			t.Run(row.label+"/"+path.name, func(t *testing.T) {
				m := firstRunScreen(80, 24)
				if row.sessions != nil {
					m.Update(&api.SessionList{Sessions: row.sessions})
				}
				if view := ansi.Strip(m.View().Content); !strings.Contains(view, "Get started") || strings.Contains(view, "New session") {
					t.Fatalf("not a fresh home page with Get started:\n%s", view)
				}
				row.check(t, m, path.reach(t, m, n, row.label))
			})
		}
	}
}

func TestFirstRunSelected80x24(t *testing.T)  { firstRunSelected(t, 80, 24) }
func TestFirstRunSelected120x40(t *testing.T) { firstRunSelected(t, 120, 40) }

// firstRunSelected renders the fresh home page after one Down, with the
// first row selected.
func firstRunSelected(t *testing.T, cols, rows int) {
	m := firstRunScreen(cols, rows)
	m.Update(press(tea.KeyDown))
	golden.RequireEqual(t, m.View().Content)
}
