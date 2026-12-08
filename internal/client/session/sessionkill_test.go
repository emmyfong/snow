package session

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/pkg/api"
)

func TestKillConfirmOffersDelete(t *testing.T) {
	for _, method := range []string{"button", "shortcut"} {
		t.Run(method, func(t *testing.T) {
			m, r := killScreen(t, 80, 24, 2)
			if screen := ansi.Strip(content(m)); !strings.Contains(screen, "It has 2 chats.") {
				t.Fatalf("missing chat count:\n%s", screen)
			}
			if method == "button" {
				clickLabel(t, m, "[ Kill and delete chats ]", leftClick)
			} else {
				m.Update(press('d', 0, "d"))
			}
			req := sentOf[*api.KillSession](r)
			if len(req) != 1 || req[0].Session != "work" || !req[0].DeleteChats {
				t.Fatalf("kill sent %+v", req)
			}
		})
	}
}

func TestKillConfirmNoChats(t *testing.T) {
	m, r := killScreen(t, 80, 24, 0)
	if strings.Contains(ansi.Strip(content(m)), "Kill and delete chats") {
		t.Fatal("offered deletion with no chat history")
	}
	m.Update(press('d', 0, "d"))
	if req := sentOf[*api.KillSession](r); len(req) != 0 {
		t.Fatalf("d sent %+v", req)
	}
	m.Update(press('y', 0, "y"))
	req := sentOf[*api.KillSession](r)
	if len(req) != 1 || req[0].DeleteChats {
		t.Fatalf("plain kill sent %+v", req)
	}
}

func TestSessionKillGolden80x24(t *testing.T)  { sessionKillGolden(t, 80, 24) }
func TestSessionKillGolden120x40(t *testing.T) { sessionKillGolden(t, 120, 40) }

func sessionKillGolden(t *testing.T, cols, rows int) {
	t.Helper()
	m, _ := killScreen(t, cols, rows, 2)
	golden.RequireEqual(t, content(m))
}

func killScreen(t *testing.T, cols, rows, chats int) (*Model, *recorder) {
	t.Helper()
	m, r := chatScreen(t, cols, rows)
	m.Update(&api.SessionList{Sessions: []api.SessionInfo{{Name: "work", State: api.StateRunning, Chats: chats}}})
	m.cmdKill("work")
	if m.confirm == nil {
		t.Fatal("kill did not ask")
	}
	return m, r
}
