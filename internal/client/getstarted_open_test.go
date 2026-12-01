package client

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/emmyfong/snow/internal/client/home"
	"github.com/emmyfong/snow/internal/client/session"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

// TestGetStartedConnectOpensLogin: the home page's Connect row creates a
// session, and its first layout with a chat pane opens the login picker.
func TestGetStartedConnectOpensLogin(t *testing.T) {
	tests := []struct {
		name  string
		login bool
	}{
		{"connect", true},
		{"plain create", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var sent []api.Message
			a := newHomeApp(func(m api.Message) { sent = append(sent, m) }, "v0.1.0", "/src", theme.Default())
			a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			a.Update(home.OpenMsg{Create: true, Login: tt.login})
			sent = nil
			a.Update(chatLayout("1"))
			got := askedKeys(sent)
			picker := strings.Contains(ansi.Strip(a.View().Content), "Log in")
			if got != tt.login || picker != tt.login {
				t.Fatalf("key list asked %v, picker shown %v; want %v:\n%s", got, picker, tt.login, ansi.Strip(a.View().Content))
			}
		})
	}
}

// chatLayout is the first layout of session name: one window with a
// focused chat pane.
func chatLayout(name string) *api.Layout {
	return &api.Layout{Session: name, Active: 1, Windows: []api.WindowInfo{{Index: 1, Name: "chat", Panes: []api.PaneInfo{
		{ID: 4, Kind: api.PaneChat, Rect: api.Rect{Y: 1, W: 80, H: 21}, Focused: true},
	}}}}
}

// askedKeys reports whether sent holds a request for the key list, which
// the login picker sends when it opens.
func askedKeys(sent []api.Message) bool {
	for _, m := range sent {
		if _, ok := m.(*api.AuthListRequest); ok {
			return true
		}
	}
	return false
}

// TestGetStartedConnectWaitsForItsLayout: Connect opens the login picker
// only in the session it created. A late layout of the session just left
// does not open it, and a refused create leaves nothing waiting.
func TestGetStartedConnectWaitsForItsLayout(t *testing.T) {
	t.Run("stale layout", func(t *testing.T) {
		var sent []api.Message
		a := newHomeApp(func(m api.Message) { sent = append(sent, m) }, "v0.1.0", "/src", theme.Default())
		a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		openSession(t, a, "old")
		a.Update(session.DetachMsg{})
		a.Update(home.OpenMsg{Create: true, Login: true})
		sent = nil
		a.Update(chatLayout("old"))
		if askedKeys(sent) || strings.Contains(ansi.Strip(a.View().Content), "Log in") {
			t.Fatalf("a layout of the session left opened the login picker:\n%s", ansi.Strip(a.View().Content))
		}
		a.Update(chatLayout("1"))
		if !askedKeys(sent) || !strings.Contains(ansi.Strip(a.View().Content), "Log in") {
			t.Fatalf("the new session's layout did not open the login picker:\n%s", ansi.Strip(a.View().Content))
		}
	})
	t.Run("refused open", func(t *testing.T) {
		var sent []api.Message
		a := newHomeApp(func(m api.Message) { sent = append(sent, m) }, "v0.1.0", "/src", theme.Default())
		a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		a.Update(home.OpenMsg{Create: true, Login: true})
		a.Update(&api.Error{Code: api.CodeAttachFailed, Message: "attach failed"})
		if _, ok := a.screen.(*home.Model); !ok {
			t.Fatalf("screen is %T, want the home page", a.screen)
		}
		a.Update(home.OpenMsg{Session: "api"})
		sent = nil
		a.Update(chatLayout("api"))
		if askedKeys(sent) || strings.Contains(ansi.Strip(a.View().Content), "Log in") {
			t.Fatalf("a later open showed the login picker:\n%s", ansi.Strip(a.View().Content))
		}
	})
}
