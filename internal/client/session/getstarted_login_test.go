package session

import (
	"testing"

	"github.com/emmyfong/snow/pkg/api"
)

// TestGetStartedLogin: after WaitForLogin, the first layout opens the login
// picker on its chat pane, once; with no chat pane, the screen says where
// the picker works.
func TestGetStartedLogin(t *testing.T) {
	terminal := api.PaneInfo{ID: 1, Kind: api.PaneTerminal, Rect: api.Rect{Y: 1, W: 49, H: 27}, Profile: "sh", Focused: true}
	chat := api.PaneInfo{ID: 2, Kind: api.PaneChat, Rect: api.Rect{X: 50, Y: 1, W: 50, H: 27}, Profile: "sh"}
	layout := func(panes ...api.PaneInfo) *api.Layout {
		return &api.Layout{Session: "1", Active: 1, Windows: []api.WindowInfo{{Index: 1, Name: "sh", Panes: panes}}}
	}
	authRequests := func(r *recorder) int {
		n := 0
		for _, msg := range r.sent {
			if _, ok := msg.(*api.AuthListRequest); ok {
				n++
			}
		}
		return n
	}

	t.Run("chat pane", func(t *testing.T) {
		r := &recorder{}
		m := New(r.send)
		m.now = fixedClock
		m.SetSize(100, 30)
		m.WaitForLogin()
		m.Update(layout(terminal, chat))
		if m.authPick == nil || m.authPane != chat.ID {
			t.Fatalf("picker open %v on pane %d; want it on the chat pane %d", m.authPick != nil, m.authPane, chat.ID)
		}
		if m.loginWait {
			t.Fatal("the screen still waits for a layout")
		}
		m.authPick = nil
		m.Update(layout(terminal, chat))
		if m.authPick != nil {
			t.Fatal("a later layout opened the picker again")
		}
		if got := authRequests(r); got != 1 {
			t.Fatalf("sent %d key list requests, want 1", got)
		}
	})
	t.Run("no chat pane", func(t *testing.T) {
		r := &recorder{}
		m := New(r.send)
		m.now = fixedClock
		m.SetSize(100, 30)
		m.WaitForLogin()
		m.Update(layout(terminal))
		if m.loginWait {
			t.Fatal("the screen still waits for a layout")
		}
		if m.authPick != nil {
			t.Fatal("the picker opened over a terminal")
		}
		if want := "The login picker works in chat panes."; m.message != want {
			t.Fatalf("message %q, want %q", m.message, want)
		}
		if got := authRequests(r); got != 0 {
			t.Fatalf("sent %d key list requests, want 0", got)
		}
	})
	t.Run("not asked", func(t *testing.T) {
		m := New((&recorder{}).send)
		m.now = fixedClock
		m.SetSize(100, 30)
		m.Update(layout(terminal))
		if m.message != "" {
			t.Fatalf("message %q without WaitForLogin", m.message)
		}
	})
}
