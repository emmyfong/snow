package agents

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

// messagesOf returns messages of session work in the queued, delivered, and
// failed states, and one of another session, which the board leaves out.
func messagesOf() []api.AgentMessage {
	return []api.AgentMessage{
		{ID: "msg_1", Session: "work", Chain: "chn_1", Sender: "p", SenderName: "planner", Recipient: "c", RecipientName: "chat", Task: "review the parser", Text: "look at the parser", State: api.MessageQueued, Auto: true, CreatedAt: base, UpdatedAt: base},
		{ID: "msg_2", Session: "work", Chain: "chn_1", Sender: "c", SenderName: "chat", Recipient: "p", RecipientName: "planner", Text: "parser done", State: api.MessageDelivered, CreatedAt: base, UpdatedAt: base},
		{ID: "msg_3", Session: "work", Chain: "chn_2", Sender: "p", SenderName: "planner", Recipient: "r", RecipientName: "reviewer", Task: "check the diff", Text: "check the diff", State: api.MessageRejected, Reason: "the recipient is gone", CreatedAt: base, UpdatedAt: base},
		{ID: "msg_4", Session: "other", Sender: "x", SenderName: "shell", Recipient: "y", RecipientName: "other", Text: "not ours", State: api.MessageQueued, CreatedAt: base, UpdatedAt: base},
	}
}

// limitChains is the exchange that stopped at its automatic turn limit,
// and an exchange of another session.
func limitChains() []api.AgentChain {
	return []api.AgentChain{
		{ID: "chn_1", Session: "work", State: api.ChainPaused, AutoTurns: api.MaxChainTurns, Limit: api.MaxChainTurns, Reason: limitReason, CreatedAt: base, UpdatedAt: base},
		{ID: "chn_9", Session: "other", State: api.ChainPaused, AutoTurns: 1, Limit: api.MaxChainTurns, Reason: "stopped by the user", CreatedAt: base, UpdatedAt: base},
	}
}

// limitReason is the reason the server gives when an exchange reaches its
// automatic turn limit.
const limitReason = "automatic turn limit reached"

// goldenBoard draws the board of three agents with the given message log at
// each size and theme of the agents golden tests.
func goldenBoard(t *testing.T, msgs []api.AgentMessage, chains []api.AgentChain) {
	t.Helper()
	for _, th := range []theme.Theme{theme.Default(), lightTheme()} {
		for _, size := range [][2]int{{80, 24}, {120, 40}} {
			t.Run(fmt.Sprintf("%s_%dx%d", th.Name, size[0], size[1]), func(t *testing.T) {
				b := board(true)
				b.SetLog(msgs, chains)
				box, _, _ := b.View(th, size[0], size[1])
				if w, h := sizeOf(box); w != size[0] || h != size[1] {
					t.Fatalf("board is %dx%d, want %dx%d", w, h, size[0], size[1])
				}
				golden.RequireEqual(t, box)
			})
		}
	}
}

// TestMessageLogGolden shows queued, delivered, and failed messages, and
// leaves out another session's message.
func TestMessageLogGolden(t *testing.T) {
	goldenBoard(t, messagesOf(), nil)
}

// TestMessageLimitGolden shows an exchange that stopped at its automatic
// turn limit: the reason, the turn count, and the queued message it kept.
func TestMessageLimitGolden(t *testing.T) {
	goldenBoard(t, messagesOf()[:1], limitChains())
}

// TestMessageLogRows: the log names the sender, the recipient, the task,
// and the state with its reason; it counts the states of the session and
// leaves out another session's messages and exchanges.
func TestMessageLogRows(t *testing.T) {
	b := board(true)
	b.SetLog(messagesOf(), limitChains())
	box, _, _ := b.View(theme.Default(), 120, 40)
	s := ansi.Strip(box)
	for _, want := range []string{
		"Messages: 1 queued, 1 delivered, 1 failed",
		"planner", "to chat", "review the parser", "queued",
		"to planner", "parser done", "delivered",
		"to reviewer", "check the diff", "the recipient is gone", "failed",
		"Paused: automatic turn limit reached (8 of 8 automatic turns)",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("board lacks %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "not ours") || strings.Contains(s, "stopped by the user") {
		t.Errorf("board shows another session's message or exchange:\n%s", s)
	}
}
