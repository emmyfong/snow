package session

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/pkg/api"
)

func TestEmptyChatDeleteConfirm(t *testing.T)  { testChatDeleteConfirm(t, false) }
func TestResumePickDeleteConfirm(t *testing.T) { testChatDeleteConfirm(t, true) }

func testChatDeleteConfirm(t *testing.T, resume bool) {
	t.Helper()
	m, r := chatScreen(t, 120, 40)
	openChatDelete(t, m, resume)
	m.Update(press(tea.KeyEscape, 0, ""))
	if m.confirm != nil || len(sentOf[*api.ConversationDelete](r)) != 0 || (m.resume != nil) != resume {
		t.Fatalf("cancel left confirmation or closed the list: %v, sent %v", m.confirm, r.sent)
	}
	m.Update(press(tea.KeyDelete, 0, ""))
	m.Update(press('y', 0, "y"))
	got := sentOf[*api.ConversationDelete](r)
	if len(got) != 1 || got[0].ID != "c9" || got[0].RequestID == "" {
		t.Fatalf("delete sent %+v", got)
	}
	r.sent = nil
	m.Update(&api.ConversationDeleted{RequestID: got[0].RequestID, ID: got[0].ID})
	reqs := sentOf[*api.ConversationListRequest](r)
	if len(reqs) == 0 {
		t.Fatal("no refresh after delete")
	}
	for _, req := range reqs {
		if req.Pane != 2 || req.Scope != api.ConversationScopeSession {
			t.Fatalf("refreshed the wrong list: %+v", req)
		}
	}
}

func openChatDelete(t *testing.T, m *Model, resume bool) {
	t.Helper()
	if resume {
		slash(m, "/resume")
	}
	list := conversations(false)
	list.Scope = api.ConversationScopeSession
	if resume {
		list.Items[0].Runtime = "claude-code"
	}
	m.Update(list)
	m.Update(press(tea.KeyDelete, 0, ""))
	scr := ansi.Strip(content(m))
	if m.confirm == nil || !strings.Contains(scr, "Delete chat") {
		t.Fatalf("confirmation missing:\n%s", scr)
	}
	if hasRuntimeNote := strings.Contains(scr, "Claude Code keeps its own"); hasRuntimeNote != resume {
		t.Fatalf("unexpected Claude transcript note: %v", hasRuntimeNote)
	}
}

func TestChatDeleteGolden(t *testing.T) {
	for _, size := range []struct {
		name       string
		cols, rows int
	}{{"80x24", 80, 24}, {"120x40", 120, 40}} {
		t.Run(size.name, func(t *testing.T) {
			t.Run("EmptyChat", func(t *testing.T) {
				m, _ := chatScreen(t, size.cols, size.rows)
				openChatDelete(t, m, false)
				golden.RequireEqual(t, content(m))
			})
			t.Run("ResumePicker", func(t *testing.T) {
				m, _ := chatScreen(t, size.cols, size.rows)
				openChatDelete(t, m, true)
				golden.RequireEqual(t, content(m))
			})
		})
	}
}
