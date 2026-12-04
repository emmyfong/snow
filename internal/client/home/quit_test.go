package home

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/pkg/api"
)

func TestQuitConfirmCancelKeepsRun(t *testing.T) {
	m := screen(80, 24, api.SessionInfo{Name: "runtime", State: api.StateRunning, Windows: 1, LastUsed: now.Add(-time.Minute), RunningClaudeChats: 1})
	m.askLeave()
	view := plainWords(m.View().Content)
	if m.confirm == nil || !strings.Contains(view, "Quit closes all sessions.") || !strings.Contains(view, "Claude is still running") || !strings.Contains(view, "chat saved") {
		t.Fatalf("running Claude chat did not open the quit confirmation: %s", ansi.Strip(m.View().Content))
	}
	if got := msgOf(m.Update(tea.KeyPressMsg(tea.Key{Code: 'n', Text: "n"}))); got != nil {
		t.Fatalf("cancel produced %#v, want no quit message", got)
	}
	if m.confirm != nil {
		t.Fatal("cancel left the confirmation open")
	}
}

func TestHomeQuitConfirmGolden80x24(t *testing.T)  { quitConfirmGolden(t, 80, 24) }
func TestHomeQuitConfirmGolden120x40(t *testing.T) { quitConfirmGolden(t, 120, 40) }

func quitConfirmGolden(t *testing.T, cols, rows int) {
	t.Helper()
	m := screen(cols, rows, api.SessionInfo{Name: "runtime", State: api.StateRunning, Windows: 1, LastUsed: now.Add(-time.Minute), RunningClaudeChats: 1})
	m.askLeave()
	golden.RequireEqual(t, m.View().Content)
}

// plainWords returns the words of a rendered view. Box borders and wrapping
// do not split a phrase.
func plainWords(view string) string {
	boxes := strings.NewReplacer("│", " ", "┌", " ", "┐", " ", "└", " ", "┘", " ", "─", " ")
	return strings.Join(strings.Fields(boxes.Replace(ansi.Strip(view))), " ")
}
