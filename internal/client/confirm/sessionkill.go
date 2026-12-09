package confirm

import (
	"fmt"

	"github.com/emmyfong/snow/pkg/api"
)

// NewKillSession offers to delete chat history when a running session has it.
func NewKillSession(name string, sessions []api.SessionInfo) *Model {
	question := fmt.Sprintf("Kill session %s and its programs?", name)
	for _, sess := range sessions {
		if sess.Name == name && sess.State != api.StateSaved && sess.Chats > 0 {
			chats := "chats"
			if sess.Chats == 1 {
				chats = "chat"
			}
			question += fmt.Sprintf("\nIt has %d %s.", sess.Chats, chats)
			return NewChoice("Kill session", question, "Kill", "Kill and delete chats", "d")
		}
	}
	return New("Kill session", question, "Kill")
}
