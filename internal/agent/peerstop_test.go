package agent

import (
	"errors"
	"testing"

	"github.com/emmyfong/snow/internal/provider"
	"github.com/emmyfong/snow/internal/provider/providertest"
)

// TestPeerMessageAfterInterrupt: after the user interrupts a run, a peer
// message does not start a turn. It is refused until the user sends a
// message or the exchange allows peers again. Both steps go through the
// loop, so the order is fixed.
func TestPeerMessageAfterInterrupt(t *testing.T) {
	waiting := providertest.Reply{Events: []provider.Event{&provider.TextDelta{Text: "Hel"}}, Wait: true}
	h := newHarness(t, nil, waiting, text("ok"))
	if err := h.conv.Send("hi"); err != nil {
		t.Fatal(err)
	}
	next[*TextDelta](t, h)
	if err := h.conv.Interrupt(); err != nil {
		t.Fatal(err)
	}
	next[*TurnEnded](t, h)
	h.waitIdle(t)

	if err := h.conv.SendPeer("from another agent", "msg-1"); !errors.Is(err, ErrPeerRefused) {
		t.Fatalf("SendPeer after an interrupt = %v, want ErrPeerRefused", err)
	}
	if !h.conv.Idle() {
		t.Fatal("a refused peer message started a turn")
	}

	if err := h.conv.AllowPeers(); err != nil {
		t.Fatal(err)
	}
	if err := h.conv.SendPeer("again", "msg-2"); err != nil {
		t.Fatalf("SendPeer after AllowPeers = %v", err)
	}
	if s := next[*TurnStarted](t, h); s.Peer != "msg-2" {
		t.Fatalf("turn started for %q, want msg-2", s.Peer)
	}
}
