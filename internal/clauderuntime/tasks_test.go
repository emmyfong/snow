package clauderuntime

import (
	"errors"
	"testing"

	"github.com/emmyfong/snow/pkg/api"
)

func TestStopChildKeepsParent(t *testing.T) {
	h := newConversationHarness(t, "conversation-children")
	sendConversation(t, h.c, api.ChatInput{Kind: api.ChatInputMessage, Text: "original"})
	waitConversation(t, h.c, func(s api.ChatSnapshot) bool { return len(s.Runtime.Tasks) == 3 })
	if err := h.c.Input(api.ChatInput{Kind: api.ChatInputStopTask, ID: "child", Run: "stale-run"}); !errors.Is(err, ErrRequest) {
		t.Fatalf("stale task generation accepted: %v", err)
	}
	sendConversation(t, h.c, api.ChatInput{Kind: api.ChatInputStopTask, ID: "child", Run: "run-1"})
	state := waitConversation(t, h.c, func(s api.ChatSnapshot) bool {
		for _, task := range s.Runtime.Tasks {
			if task.ID == "child" {
				return terminalTask(task.State)
			}
		}
		return false
	})
	if !state.Running {
		t.Fatal("child stop ended its parent")
	}
	for _, task := range state.Runtime.Tasks {
		if task.ID == "sibling" && task.State != "running" || task.ID == "grandchild" && !terminalTask(task.State) {
			t.Fatalf("child stop affected the wrong ownership set: %+v", state.Runtime.Tasks)
		}
	}
}
