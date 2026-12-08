package session

import (
	"fmt"
	"strconv"

	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/confirm"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

func (m *Model) confirmConversationDelete(it api.ConversationInfo) tea.Cmd {
	if it.Open {
		return m.ShowError("Close the chat first.")
	}
	title := ui.PlainLine(it.Title)
	if title == "" {
		title = ui.PlainLine(it.ID)
	}
	question := fmt.Sprintf("Delete %q? Snow removes its saved copy. This cannot be undone.", title)
	if it.Runtime == "claude-code" {
		question += " Claude Code keeps its own transcript."
	}
	popup := confirm.New("Delete chat", question, "Delete")
	if box, _, _ := popup.View(m.theme, m.cols, m.windowRows()); box == "" {
		return m.ShowError("Window too small for the delete confirmation.")
	}
	m.deleteChatSeq++
	m.confirm = &confirmation{
		popup: popup,
		msg:   &api.ConversationDelete{RequestID: strconv.FormatUint(m.deleteChatSeq, 10), ID: it.ID},
	}
	return nil
}

func (m *Model) refreshConversations() {
	if m.resume != nil {
		m.resume.Refresh()
		m.send(m.resume.Request())
	}
	for id, p := range m.own {
		if c, ok := p.(chatPane); ok {
			c.RefreshConversations()
			m.sendListRequest(id)
		}
	}
}
