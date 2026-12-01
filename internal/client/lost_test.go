package client

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"

	"github.com/emmyfong/snow/internal/client/session"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

// quits reports whether cmd ends the program.
func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

// lostApp returns an app on the home page of a cols by rows terminal. sent
// collects what it sends to the server.
func lostApp(cols, rows int) (a *app, sent *[]api.Message) {
	sent = new([]api.Message)
	a = newHomeApp(func(m api.Message) { *sent = append(*sent, m) }, "v0.1.0", "", theme.Default())
	a.Update(tea.WindowSizeMsg{Width: cols, Height: rows})
	return a, sent
}

// TestLostConnectionWaitsForKey: when the server goes away, the screen says
// so and stays until a key, so the reason is seen in a terminal window that
// closes when snow exits. The key quits with ErrConnectionLost.
func TestLostConnectionWaitsForKey(t *testing.T) {
	a, _ := lostApp(80, 24)
	openSession(t, a, "work")
	if _, cmd := a.Update(connClosedMsg{}); quits(cmd) {
		t.Fatal("the client quit when the connection closed, before a key")
	}
	if !errors.Is(a.result.Err, ErrConnectionLost) {
		t.Fatalf("result error = %v, want ErrConnectionLost", a.result.Err)
	}
	screen := ansi.Strip(a.View().Content)
	for _, want := range []string{"Connection lost", "Lost connection to the Snow server.", "Run snow to start it again.", "Press any key to close."} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen does not say %q:\n%s", want, screen)
		}
	}
	if _, cmd := a.Update(tea.KeyPressMsg{Code: 'x', Text: "x"}); !quits(cmd) {
		t.Fatal("a key did not close the client")
	}
	if !errors.Is(a.result.Err, ErrConnectionLost) {
		t.Fatalf("result error after the key = %v, want ErrConnectionLost", a.result.Err)
	}
}

// TestLostConnectionClickCloses: a click closes the client too, because the
// mouse and the keys are equals. Moving the mouse does not.
func TestLostConnectionClickCloses(t *testing.T) {
	for _, button := range []tea.MouseButton{tea.MouseLeft, tea.MouseRight} {
		a, _ := lostApp(80, 24)
		a.Update(connClosedMsg{})
		if _, cmd := a.Update(tea.MouseMotionMsg{X: 3, Y: 3}); quits(cmd) {
			t.Fatal("moving the mouse closed the client")
		}
		if _, cmd := a.Update(tea.MouseClickMsg{X: 3, Y: 3, Button: button}); !quits(cmd) {
			t.Fatalf("a click with button %v did not close the client", button)
		}
	}
}

// TestLostConnectionSendsNothing: the connection is gone, so nothing that
// arrives after it closed reaches the server or the screen. A new size
// redraws the box at that size.
func TestLostConnectionSendsNothing(t *testing.T) {
	a, sent := lostApp(80, 24)
	openSession(t, a, "work")
	a.Update(connClosedMsg{})
	before := len(*sent)
	for _, msg := range []tea.Msg{
		tea.WindowSizeMsg{Width: 100, Height: 30},
		tea.PasteMsg{Content: "ls\n"},
		tea.FocusMsg{},
		&api.Layout{Session: "other", Windows: []api.WindowInfo{{Panes: []api.PaneInfo{{ID: 1, Rect: api.Rect{W: 100, H: 29}}}}}},
	} {
		if _, cmd := a.Update(msg); cmd != nil {
			t.Errorf("%T gave a command after the connection closed", msg)
		}
	}
	if _, cmd := a.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); !quits(cmd) {
		t.Fatal("Enter did not close the client")
	}
	if got := (*sent)[before:]; len(got) > 0 {
		t.Fatalf("sent %#v after the connection closed, want nothing", got)
	}
	if _, ok := a.screen.(*session.Model); !ok || a.result.Session != "work" {
		t.Fatalf("screen %T for session %q, want the session screen of work unchanged", a.screen, a.result.Session)
	}
	rows := strings.Split(a.View().Content, "\n")
	if len(rows) != 30 || ansi.StringWidth(rows[0]) != 100 {
		t.Fatalf("view is %d rows of %d cells, want 30 of 100", len(rows), ansi.StringWidth(rows[0]))
	}
}

// TestLostConnectionWhen: the box shows whenever the server goes away,
// also on the home page after a detach, where a later snow would start a
// new server without the user's sessions. An error already set means the
// client is quitting for that reason, so it quits at once.
func TestLostConnectionWhen(t *testing.T) {
	refused := errors.New("refused")
	tests := []struct {
		name     string
		setup    func(t *testing.T, a *app)
		wantLost bool
		wantErr  error
	}{
		{"attached", func(t *testing.T, a *app) { openSession(t, a, "work") }, true, ErrConnectionLost},
		{"home page", func(*testing.T, *app) {}, true, ErrConnectionLost},
		{"after a detach", func(t *testing.T, a *app) {
			openSession(t, a, "work")
			a.Update(session.DetachMsg{})
			if !a.result.Detached {
				t.Fatal("the detach did not mark the result")
			}
		}, true, ErrConnectionLost},
		{"after an error", func(_ *testing.T, a *app) { a.result.Err = refused }, false, refused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, _ := lostApp(80, 24)
			tt.setup(t, a)
			_, cmd := a.Update(connClosedMsg{})
			if got := quits(cmd); got == tt.wantLost {
				t.Errorf("quit at once = %v, want %v", got, !tt.wantLost)
			}
			if a.lost != tt.wantLost {
				t.Errorf("lost = %v, want %v", a.lost, tt.wantLost)
			}
			if !errors.Is(a.result.Err, tt.wantErr) {
				t.Errorf("result error = %v, want %v", a.result.Err, tt.wantErr)
			}
		})
	}
}

// TestLostConnectionFitsSmallScreens: the box wraps its text on a narrow
// screen and never draws past the screen's edges.
func TestLostConnectionFitsSmallScreens(t *testing.T) {
	for _, size := range [][2]int{{30, 10}, {12, 5}, {5, 3}, {3, 2}, {1, 1}} {
		cols, rows := size[0], size[1]
		a, _ := lostApp(cols, rows)
		a.Update(connClosedMsg{})
		lines := strings.Split(a.View().Content, "\n")
		if len(lines) != rows {
			t.Errorf("%dx%d: %d rows, want %d", cols, rows, len(lines), rows)
		}
		for i, l := range lines {
			if w := ansi.StringWidth(l); w != cols {
				t.Errorf("%dx%d: row %d is %d cells, want %d", cols, rows, i, w, cols)
			}
		}
	}
	a, _ := lostApp(30, 10)
	a.Update(connClosedMsg{})
	if screen := ansi.Strip(a.View().Content); !strings.Contains(screen, "Snow") || !strings.Contains(screen, "Press any key") {
		t.Errorf("the wrapped box lost its text:\n%s", screen)
	}
	empty := &app{lost: true, theme: theme.Default()}
	if got := empty.View().Content; got != "" {
		t.Errorf("view before any size = %q, want nothing", got)
	}
}

func TestLostConnectionGolden80x24(t *testing.T)  { lostGolden(t, 80, 24) }
func TestLostConnectionGolden120x40(t *testing.T) { lostGolden(t, 120, 40) }

func lostGolden(t *testing.T, cols, rows int) {
	a, _ := lostApp(cols, rows)
	a.Update(connClosedMsg{})
	golden.RequireEqual(t, a.View().Content)
}
