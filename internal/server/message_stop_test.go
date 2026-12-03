package server

import (
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/msgstore"
	"github.com/emmyfong/snow/pkg/api"
)

// stopRecipient is the conversation of a peer in the stop tests. Only the
// methods the message service calls on it are real.
type stopRecipient struct {
	conversation
	idle, dropOK bool
	sent         chan string
}

func (f *stopRecipient) Idle() bool                    { return f.idle }
func (f *stopRecipient) SendPeer(_, id string) error   { f.sent <- id; return nil }
func (f *stopRecipient) DropPeer(string) (bool, error) { return f.dropOK, nil }
func (f *stopRecipient) AllowPeers() error             { return nil }

// stopService returns a message service with peers A (sender) and B
// (recipient) in session work, and a store with an active chain chn_t.
func stopService(t *testing.T, b *stopRecipient) (*messageService, *msgstore.Store, api.AgentMessage) {
	t.Helper()
	store, err := msgstore.Open(filepath.Join(t.TempDir(), "messages.json"))
	if err != nil {
		t.Fatal(err)
	}
	m := newMessageService(store, time.Now, slog.Default())
	// The chain is made after the service starts: a start pauses active chains.
	now := time.Now()
	if err := store.PutChain(api.AgentChain{ID: "chn_t", Session: "work", State: api.ChainActive, Limit: api.MaxChainTurns, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	msg := api.AgentMessage{
		ID: msgstore.MessageID(), Session: "work", Chain: "chn_t", Sender: "A", SenderName: "a",
		Recipient: "B", RecipientName: "b", Text: "hi", Auto: true, State: api.MessageQueued, CreatedAt: now, UpdatedAt: now,
	}
	if err := store.Put(msg); err != nil {
		t.Fatal(err)
	}
	m.peers = &peerSet{byID: map[string]messagePeer{
		"A": {ID: "A", Name: "a", Session: "work", Receives: true, Conv: &stopRecipient{sent: make(chan string, 8)}},
		"B": {ID: "B", Name: "b", Session: "work", Receives: true, Conv: b},
	}}
	return m, store, msg
}

// stateOf returns the state of message id in store.
func stateOf(store *msgstore.Store, id string) string {
	for _, m := range store.Messages() {
		if m.ID == id {
			return m.State
		}
	}
	return ""
}

// TestStopRejectsDroppedPeerMessage: the user stops a run whose delivered
// message is still in its queue. The service takes the message back, so it
// is rejected, not left waiting for an acknowledgement.
func TestStopRejectsDroppedPeerMessage(t *testing.T) {
	b := &stopRecipient{dropOK: true, sent: make(chan string, 8)}
	m, store, msg := stopService(t, b)
	if _, _, err := store.Update(msg.ID, api.MessageDelivered, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	m.delivering["B"] = msg.ID
	m.stopAgent("B")
	if got := stateOf(store, msg.ID); got != api.MessageRejected {
		t.Fatalf("message after a stop that drops it = %q, want %q", got, api.MessageRejected)
	}
}

// TestPumpAppliesStopBeforeDelivery: a stop the user sent is applied before
// the pump starts a queued automatic message of the stopped exchange.
func TestPumpAppliesStopBeforeDelivery(t *testing.T) {
	b := &stopRecipient{idle: true, sent: make(chan string, 8)}
	m, _, _ := stopService(t, b)
	m.events <- turnEvent{kind: "stop", agent: "A"}
	m.pumpAll()
	select {
	case id := <-b.sent:
		t.Fatalf("a message of a stopped exchange was delivered: %s", id)
	case <-time.After(200 * time.Millisecond):
	}
}
