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

func TestKillConfirmOffersDelete(t *testing.T) {
	for _, method := range []string{"button", "shortcut"} {
		t.Run(method, func(t *testing.T) {
			m := killScreen(t, 80, 24, 1)
			var cmd tea.Cmd
			if method == "button" {
				cmd = clickKillAndDelete(t, m)
			} else {
				cmd = m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
			}
			if got := msgOf(cmd); !isKill(got, true) {
				t.Fatalf("kill and delete sent %#v", got)
			}
		})
	}
}

func TestKillConfirmNoChats(t *testing.T) {
	m := killScreen(t, 80, 24, 0)
	if strings.Contains(ansi.Strip(m.View().Content), "Kill and delete chats") {
		t.Fatal("offered deletion with no chat history")
	}
	if got := msgOf(m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})); got != nil {
		t.Fatalf("d sent %#v", got)
	}
	if got := msgOf(m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})); !isKill(got, false) {
		t.Fatalf("plain kill sent %#v", got)
	}
}

func isKill(got tea.Msg, deleteChats bool) bool {
	if sent, ok := got.(SendMsg); ok {
		if req, ok := sent.Msg.(*api.KillSession); ok {
			return req.Session == "api" && req.DeleteChats == deleteChats
		}
	}
	return false
}

func clickKillAndDelete(t *testing.T, m *Model) tea.Cmd {
	t.Helper()
	for y, line := range strings.Split(ansi.Strip(m.View().Content), "\n") {
		if i := strings.Index(line, "[ Kill and delete chats ]"); i >= 0 {
			x := ansi.StringWidth(line[:i]) + 1
			return m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		}
	}
	t.Fatal("kill and delete button missing")
	return nil
}

func TestHomeKillChatsGolden80x24(t *testing.T)  { homeKillChatsGolden(t, 80, 24) }
func TestHomeKillChatsGolden120x40(t *testing.T) { homeKillChatsGolden(t, 120, 40) }

func homeKillChatsGolden(t *testing.T, cols, rows int) {
	t.Helper()
	m := killScreen(t, cols, rows, 3)
	golden.RequireEqual(t, m.View().Content)
}

func killScreen(t *testing.T, cols, rows, chats int) *Model {
	t.Helper()
	info := session("api", time.Minute, 0)
	info.Chats = chats
	m := screen(cols, rows, info)
	typeText(m, "/kill api")
	if got := enter(m); got != nil || m.confirm == nil {
		t.Fatalf("kill sent %#v before confirmation", got)
	}
	return m
}
