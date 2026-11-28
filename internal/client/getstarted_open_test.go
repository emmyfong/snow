package client

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/emmyfong/snow/internal/client/home"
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
			a.Update(&api.Layout{Session: "1", Active: 1, Windows: []api.WindowInfo{{Index: 1, Name: "chat", Panes: []api.PaneInfo{
				{ID: 4, Kind: api.PaneChat, Rect: api.Rect{Y: 1, W: 80, H: 21}, Focused: true},
			}}}})
			got := false
			for _, m := range sent {
				if _, ok := m.(*api.AuthListRequest); ok {
					got = true
				}
			}
			picker := strings.Contains(ansi.Strip(a.View().Content), "Log in")
			if got != tt.login || picker != tt.login {
				t.Fatalf("key list asked %v, picker shown %v; want %v:\n%s", got, picker, tt.login, ansi.Strip(a.View().Content))
			}
		})
	}
}
