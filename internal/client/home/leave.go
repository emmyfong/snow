package home

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/confirm"
	"github.com/emmyfong/snow/pkg/api"
)

func (m *Model) askLeave() tea.Cmd {
	count := 0
	claudeChats := 0
	for _, session := range m.sessions {
		if session.State == api.StateRunning {
			count++
			claudeChats += session.RunningClaudeChats
		}
	}
	if claudeChats > 0 {
		question := "Quit closes all sessions. Claude is still running in 1 chat. Quit stops that run and keeps its chat saved."
		if claudeChats > 1 {
			question = fmt.Sprintf("Quit closes all sessions. Claude is still running in %d chats. Quit stops each run and keeps its chats saved.", claudeChats)
		}
		m.confirm = confirm.New("Quit Snow", question, "Quit")
		m.leaving = true
		return nil
	}
	question := "Leave Snow?"
	switch {
	case count == 1:
		question = "Leave Snow? Your 1 session keeps running."
	case count >= 2:
		question = fmt.Sprintf("Leave Snow? Your %d sessions keep running.", count)
	}
	m.confirm = confirm.New("Leave Snow", question, "Leave")
	m.leaving = true
	return nil
}
