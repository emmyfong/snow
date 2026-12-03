package server

import (
	"strings"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/provider"
	"github.com/emmyfong/snow/internal/provider/providertest"
	"github.com/emmyfong/snow/internal/tool"
	"github.com/emmyfong/snow/pkg/api"
)

// lastUser returns the text of the newest user message in req, and whether
// the newest message is a tool result the agent sent back to the model.
func lastUser(req provider.Request) (string, bool) {
	if n := len(req.Messages); n > 0 {
		for _, b := range req.Messages[n-1].Content {
			if _, ok := b.(*provider.ToolResult); ok {
				return "", true
			}
		}
	}
	for i := len(req.Messages) - 1; i >= 0; i-- {
		m := req.Messages[i]
		if m.Role != provider.RoleUser {
			continue
		}
		var sb strings.Builder
		for _, b := range m.Content {
			if t, ok := b.(*provider.Text); ok {
				sb.WriteString(t.Text)
			}
		}
		if sb.Len() > 0 {
			return sb.String(), false
		}
	}
	return "", false
}

// exchangeScript plays the agents of a two-agent test. A turn whose text
// says "start" sends a message to recipient, then answers "sent". A turn
// that says "long task" waits, as a run still at work does. Any other turn
// answers "ok".
func exchangeScript(recipient string) func(provider.Request) providertest.Reply {
	return func(req provider.Request) providertest.Reply {
		text, afterTool := lastUser(req)
		switch {
		case afterTool:
			return reply("sent")
		case strings.Contains(text, "start"):
			return toolUseReply("send_message", `{"recipient":"`+recipient+`","text":"follow up"}`)
		case strings.Contains(text, "long task"):
			return providertest.Reply{Wait: true}
		}
		return reply("ok")
	}
}

// TestAgentMessageAfterStop: the user stops a run that no message is in
// flight for. A queued message from its exchange must not wake it.
func TestAgentMessageAfterStop(t *testing.T) {
	opts, fake, _ := chatOptions(t)
	opts.Chat.Tools = tool.Builtin()
	s := New(opts)
	t.Cleanup(s.Close)
	c := connect(t, s, 100, 30)
	_, toPane, from, to := twoChats(t, c)
	waitPeers(t, s, from)
	fake.SetScript(exchangeScript(to))

	// The second chat runs a turn the user started and waits for it.
	say(c, toPane, "long task")
	c.WaitChat(toPane, func(s *api.ChatSnapshot) bool { return s.Running })

	// The first chat receives a message from the second, which the user
	// delivers. Its turn sends a follow-up to the second chat, which is busy.
	receipt, err := s.messages.Send(t.Context(), to, from, "", "start")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.messages.Deliver(receipt.ID); err != nil {
		t.Fatal(err)
	}
	waitMessages(t, s, func(msgs []api.AgentMessage) bool {
		for _, m := range msgs {
			if m.Auto && m.Recipient == to && m.State == api.MessageQueued {
				return true
			}
		}
		return false
	})

	c.Send(&api.ChatInput{Pane: toPane, Agent: c.Chat(toPane).Agent, Kind: api.ChatInputInterrupt})
	c.WaitChat(toPane, idle)
	time.Sleep(300 * time.Millisecond)

	if snap := c.Chat(toPane); snap.Running {
		t.Fatalf("a message woke the stopped run: %+v", snap)
	}
	msgs, chains := messageLog(t, s)
	for _, m := range msgs {
		if m.Recipient == to && m.Auto && m.State != api.MessageQueued {
			t.Fatalf("the stopped run received %+v", m)
		}
	}
	for _, ch := range chains {
		if ch.State == api.ChainActive {
			t.Fatalf("the exchange stayed active after the stop: %+v", ch)
		}
	}
}

// TestAgentMessageWakePolicy: a message starts a turn only when the user
// delivers it, or when it is sent inside an exchange the user started.
func TestAgentMessageWakePolicy(t *testing.T) {
	opts, fake, _ := chatOptions(t)
	opts.Chat.Tools = tool.Builtin()
	s := New(opts)
	t.Cleanup(s.Close)
	c := connect(t, s, 100, 30)
	_, toPane, from, to := twoChats(t, c)
	waitPeers(t, s, from)
	fake.SetScript(exchangeScript(to))

	// A message sent with no exchange waits. It starts nothing.
	receipt, err := s.messages.Send(t.Context(), from, to, "", "look at this")
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if snap := c.Chat(toPane); snap.Running || len(snap.Entries) != 0 {
		t.Fatalf("an undelivered message started a turn: %+v", snap)
	}
	if len(fake.Requests()) != 0 {
		t.Fatal("an undelivered message reached the model")
	}

	// The user's Deliver starts the turn.
	if err := s.messages.Deliver(receipt.ID); err != nil {
		t.Fatal(err)
	}
	waitMessages(t, s, func(msgs []api.AgentMessage) bool {
		return len(msgs) == 1 && msgs[0].State == api.MessageAcknowledged
	})
	c.WaitChat(toPane, func(s *api.ChatSnapshot) bool { return idle(s) && lastReply(s) == "ok" })
}
