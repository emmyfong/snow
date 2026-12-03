package server

import (
	"context"
	"strconv"
	"testing"

	"github.com/emmyfong/snow/internal/apitest"
	"github.com/emmyfong/snow/pkg/api"
)

// TestAgentMessageDeliveryStates: a message starts queued. A delivery to a
// live recipient ends acknowledged. A message whose recipient left before
// delivery ends rejected, with the reason.
func TestAgentMessageDeliveryStates(t *testing.T) {
	opts, _, _ := chatOptions(t, reply("got it"))
	s := New(opts)
	t.Cleanup(s.Close)
	c := connect(t, s, 100, 30)
	pane1, _, from, to := twoChats(t, c)
	waitPeers(t, s, from)
	ctx := context.Background()

	acked, err := s.messages.Send(ctx, from, to, "", "first")
	if err != nil {
		t.Fatal(err)
	}
	if acked.State != api.MessageQueued {
		t.Fatalf("new message state = %q, want queued", acked.State)
	}
	if err := s.messages.Deliver(acked.ID); err != nil {
		t.Fatal(err)
	}
	msgs := waitMessages(t, s, func(msgs []api.AgentMessage) bool {
		return len(msgs) == 1 && msgs[0].State == api.MessageAcknowledged
	})
	if msgs[0].Reason != "" {
		t.Fatalf("an acknowledged message kept a reason: %+v", msgs[0])
	}

	gone, err := s.messages.Send(ctx, to, from, "", "second")
	if err != nil {
		t.Fatal(err)
	}
	closeChat(t, c, pane1)
	waitNoPeers(t, s, to)
	if err := s.messages.Deliver(gone.ID); err != nil {
		t.Fatal(err)
	}
	msgs = waitMessages(t, s, func(msgs []api.AgentMessage) bool {
		for _, m := range msgs {
			if m.ID == gone.ID {
				return m.State == api.MessageRejected
			}
		}
		return false
	})
	for _, m := range msgs {
		if m.ID == gone.ID && m.Reason == "" {
			t.Fatalf("a rejected message has no reason: %+v", m)
		}
	}
}

// TestAgentMessageCapability: the agent list names the transport and the
// runtime version a message reaches a Snow chat through.
func TestAgentMessageCapability(t *testing.T) {
	s, _, _ := newChatServer(t)
	c := connect(t, s, 100, 30)
	pane := openChat(t, c)
	list := c.WaitAgents(func(list []api.AgentInfo) bool {
		_, ok := agentOf(list, pane)
		return ok
	})
	a, _ := agentOf(list, pane)
	want := api.MessageCapability{
		Receives: true, Transport: api.MessageTransportChatQueue,
		Runtime: "snow-agent", Version: strconv.Itoa(api.ProtocolVersion),
	}
	if a.Messaging != want {
		t.Fatalf("messaging = %+v, want %+v", a.Messaging, want)
	}
}

// closeChat closes one chat pane.
func closeChat(t *testing.T, c *apitest.Client, pane int) {
	t.Helper()
	c.Send(&api.Command{Op: api.OpClose, Target: pane})
}

// waitNoPeers waits until from can reach no agent.
func waitNoPeers(t *testing.T, s *Server, from string) {
	t.Helper()
	eventually(t, "the recipient to leave", func() bool {
		peers, err := s.messages.Peers(context.Background(), from)
		return err == nil && len(peers) == 0
	})
}
