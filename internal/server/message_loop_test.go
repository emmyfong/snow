package server

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/apitest"
	"github.com/emmyfong/snow/internal/provider"
	"github.com/emmyfong/snow/internal/provider/providertest"
	"github.com/emmyfong/snow/internal/tool"
	"github.com/emmyfong/snow/pkg/api"
)

// pingPong plays two agents that answer each other. Text that says "ping"
// is received by the second agent, which answers "pong" to the first. Text
// that says "pong" is received by the first, which answers "ping" to the
// second. When holdAt is positive, the turn that sends the holdAt-th reply
// waits after its tool result, once, as a run still at work does; held is
// closed when that happens. The script runs under the Fake's lock, so its
// counters need no lock.
func pingPong(first, second string, holdAt int, held chan<- struct{}) func(provider.Request) providertest.Reply {
	sends, holding := 0, false
	return func(req provider.Request) providertest.Reply {
		text, afterTool := lastUser(req)
		switch {
		case afterTool:
			if holdAt > 0 && sends == holdAt && !holding {
				holding = true
				if held != nil {
					close(held)
				}
				return providertest.Reply{Wait: true}
			}
			return reply("sent")
		case strings.Contains(text, "ping"):
			sends++
			return toolUseReply("send_message", `{"recipient":"`+first+`","text":"pong"}`)
		case strings.Contains(text, "pong"):
			sends++
			return toolUseReply("send_message", `{"recipient":"`+second+`","text":"ping"}`)
		}
		return reply("ok")
	}
}

// waitChains waits until the server holds a chain log that matches.
func waitChains(t *testing.T, s *Server, match func([]api.AgentChain) bool) []api.AgentChain {
	t.Helper()
	var got []api.AgentChain
	eventually(t, "the message chain log", func() bool {
		_, chains := messageLog(t, s)
		if !match(chains) {
			return false
		}
		got = chains
		return true
	})
	return got
}

// drain reads the server's messages for d, so the client's snapshots catch
// up with the server. A snapshot changes only when the client reads it.
func drain(t *testing.T, c *apitest.Client, d time.Duration) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if _, err := c.Next(20 * time.Millisecond); err != nil && !errors.Is(err, apitest.ErrTimeout) {
			t.Fatal(err)
		}
	}
}

// countState counts the messages in state.
func countState(msgs []api.AgentMessage, state string) int {
	n := 0
	for _, m := range msgs {
		if m.State == state {
			n++
		}
	}
	return n
}

// TestAgentMessageLoopLimit: two agents answer each other with no user
// turn in between. The chain stops at its automatic turn limit, the
// message that would start the next turn stays queued, and an explicit
// Resume starts the exchange again.
func TestAgentMessageLoopLimit(t *testing.T) {
	opts, fake, _ := chatOptions(t)
	opts.Chat.Tools = tool.Builtin()
	s := New(opts)
	t.Cleanup(s.Close)
	c := connect(t, s, 100, 30)
	pane1, pane2, from, to := twoChats(t, c)
	waitPeers(t, s, from)
	fake.SetScript(pingPong(from, to, 0, nil))

	receipt, err := s.messages.Send(context.Background(), from, to, "", "ping")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.messages.Deliver(receipt.ID); err != nil {
		t.Fatal(err)
	}
	chains := waitChains(t, s, func(chains []api.AgentChain) bool {
		return len(chains) == 1 && chains[0].State == api.ChainPaused && chains[0].Reason == chainLimitReason
	})
	if chains[0].AutoTurns != api.MaxChainTurns {
		t.Fatalf("automatic turns = %d, want %d", chains[0].AutoTurns, api.MaxChainTurns)
	}
	// The user's delivery is not counted. Each automatic turn delivers one
	// message, and the last reply waits for the next turn.
	msgs, _ := messageLog(t, s)
	if got := countState(msgs, api.MessageAcknowledged); got != api.MaxChainTurns+1 {
		t.Fatalf("acknowledged = %d, want %d", got, api.MaxChainTurns+1)
	}
	last := msgs[len(msgs)-1]
	if last.State != api.MessageQueued || !last.Auto || last.Chain != chains[0].ID {
		t.Fatalf("the waiting message = %+v", last)
	}

	// The turn that sent the waiting message still gets its tool result
	// and replies. Nothing else starts while the chain waits for the user.
	eventually(t, "both turns to end", func() bool {
		running := false
		s.call(func(st *state) {
			for _, pane := range []int{pane1, pane2} {
				if _, p := st.findChat(pane); p == nil || p.chat.snap.Running {
					running = true
				}
			}
		})
		return !running
	})
	before := len(fake.Requests())
	time.Sleep(300 * time.Millisecond)
	if n := len(fake.Requests()); n != before {
		t.Fatalf("the paused chain made %d model requests", n-before)
	}

	if err := s.messages.Resume(chains[0].ID); err != nil {
		t.Fatal(err)
	}
	waitMessages(t, s, func(msgs []api.AgentMessage) bool {
		return countState(msgs, api.MessageAcknowledged) > api.MaxChainTurns+1
	})
}

// TestAgentMessageManualStop: the user stops a run that waits at work while
// a message from the other agent is queued for it. The queued message does
// not start a turn, and a new message to the stopped agent does not wake it.
func TestAgentMessageManualStop(t *testing.T) {
	opts, fake, _ := chatOptions(t)
	opts.Chat.Tools = tool.Builtin()
	s := New(opts)
	t.Cleanup(s.Close)
	c := connect(t, s, 100, 30)
	pane1, pane2, from, to := twoChats(t, c)
	waitPeers(t, s, from)
	held := make(chan struct{})
	// The second agent receives the third ping and waits after its reply.
	fake.SetScript(pingPong(from, to, 3, held))

	receipt, err := s.messages.Send(context.Background(), from, to, "", "ping")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.messages.Deliver(receipt.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case <-held:
	case <-time.After(15 * time.Second):
		t.Fatal("the second agent never started its waiting turn")
	}
	// The first agent answers the reply, and its message queues for the
	// second agent, which is still at work.
	eventually(t, "a message queued for the waiting run", func() bool {
		drain(t, c, 20*time.Millisecond)
		msgs, _ := messageLog(t, s)
		for _, m := range msgs {
			if m.State == api.MessageQueued && m.Recipient == to {
				return true
			}
		}
		return false
	})
	if !c.Chat(pane2).Running {
		t.Fatalf("the second agent is not running: %+v", c.Chat(pane2))
	}

	c.Send(&api.ChatInput{Pane: pane2, Agent: c.Chat(pane2).Agent, Kind: api.ChatInputInterrupt})
	c.WaitChat(pane2, idle)
	waitChains(t, s, func(chains []api.AgentChain) bool {
		return len(chains) == 1 && chains[0].State == api.ChainPaused && chains[0].Reason == chainStoppedReason
	})

	// A new message to the stopped agent waits too: it starts a paused
	// chain of its own.
	if _, err := s.messages.Send(context.Background(), from, to, "", "queued while stopped"); err != nil {
		t.Fatal(err)
	}
	before := len(fake.Requests())
	drain(t, c, 300*time.Millisecond)
	if n := len(fake.Requests()); n != before {
		t.Fatalf("a stopped exchange made %d model requests", n-before)
	}
	if c.Chat(pane1).Running || c.Chat(pane2).Running {
		t.Fatalf("a run restarted after the stop: %+v %+v", c.Chat(pane1), c.Chat(pane2))
	}
	msgs, _ := messageLog(t, s)
	if got := countState(msgs, api.MessageQueued); got != 2 {
		t.Fatalf("queued = %d, want 2: %+v", got, msgs)
	}
}

// TestResumeReachesStoppedParticipant: the user stops an agent that sent
// messages in an exchange but has nothing queued. Resume lifts the refusal
// for every participant, so a reply the exchange sends to that agent is
// delivered, not refused.
func TestResumeReachesStoppedParticipant(t *testing.T) {
	opts, fake, _ := chatOptions(t)
	opts.Chat.Tools = tool.Builtin()
	s := New(opts)
	t.Cleanup(s.Close)
	c := connect(t, s, 100, 30)
	pane1, _, from, to := twoChats(t, c)
	waitPeers(t, s, from)
	fake.SetScript(pingPong(from, to, 0, nil))
	receipt, err := s.messages.Send(context.Background(), from, to, "", "ping")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.messages.Deliver(receipt.ID); err != nil {
		t.Fatal(err)
	}
	chains := waitChains(t, s, func(chains []api.AgentChain) bool {
		return len(chains) == 1 && chains[0].State == api.ChainPaused && chains[0].Reason == chainLimitReason
	})

	// The sender of the waiting message stops, then the user resumes.
	msgs, _ := messageLog(t, s)
	sender := msgs[len(msgs)-1].Sender
	before := 0
	for _, m := range msgs {
		if m.Recipient == sender && m.State == api.MessageAcknowledged {
			before++
		}
	}
	stopPane := pane1
	if c.Chat(pane1).Conversation != sender {
		stopPane = 2
	}
	c.Send(&api.ChatInput{Pane: stopPane, Agent: c.Chat(stopPane).Agent, Kind: api.ChatInputInterrupt})
	// The resume goes over the same connection as the interrupt. The server
	// handles them in order, so the stop is applied before the resume. An
	// idle wait alone can return before the interrupt was handled.
	c.Send(&api.Command{Op: api.OpResumeChain, Args: map[string]string{api.ArgChain: chains[0].ID}})
	waitChains(t, s, func(chains []api.AgentChain) bool {
		return len(chains) == 1 && chains[0].State == api.ChainActive
	})
	waitMessages(t, s, func(msgs []api.AgentMessage) bool {
		n := 0
		for _, m := range msgs {
			if m.Recipient == sender && m.State == api.MessageAcknowledged {
				n++
			}
		}
		return n > before
	})
}

// TestDeliverToStoppedAgentLeavesChainPaused: the user delivers a message to
// an agent they stopped. The agent refuses it, so the exchange must not stay
// active, or the chain would run with nothing to wake it.
func TestDeliverToStoppedAgentLeavesChainPaused(t *testing.T) {
	opts, _, _ := chatOptions(t)
	opts.Chat.Tools = tool.Builtin()
	s := New(opts)
	t.Cleanup(s.Close)
	c := connect(t, s, 100, 30)
	_, toPane, from, to := twoChats(t, c)
	waitPeers(t, s, from)
	c.Send(&api.ChatInput{Pane: toPane, Agent: c.Chat(toPane).Agent, Kind: api.ChatInputInterrupt})
	c.WaitChat(toPane, idle)
	receipt, err := s.messages.Send(context.Background(), from, to, "", "look at this")
	if err != nil {
		t.Fatal(err)
	}
	_ = s.messages.Deliver(receipt.ID)
	drain(t, c, 300*time.Millisecond)
	_, chains := messageLog(t, s)
	for _, ch := range chains {
		if ch.State == api.ChainActive {
			t.Fatalf("a refused delivery left the exchange active: %+v", ch)
		}
	}
}
