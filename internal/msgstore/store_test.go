package msgstore

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/emmyfong/snow/pkg/api"
)

func at(minute int) time.Time {
	return time.Date(2026, 11, 21, 9, minute, 0, 0, time.UTC)
}

func msg(id string, minute int) api.AgentMessage {
	return api.AgentMessage{
		ID: id, Session: "work", Chain: "chn_1", Sender: "conv-a", Recipient: "conv-b",
		Text: "hello", State: api.MessageQueued, CreatedAt: at(minute), UpdatedAt: at(minute),
	}
}

// TestStoreRoundTrip: messages and chains survive a reopen, in order.
func TestStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "messages.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put(msg("msg_1", 0)); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(msg("msg_2", 1)); err != nil {
		t.Fatal(err)
	}
	chain := api.AgentChain{ID: "chn_1", Session: "work", State: api.ChainPaused, Limit: api.MaxChainTurns, CreatedAt: at(0), UpdatedAt: at(0)}
	if err := s.PutChain(chain); err != nil {
		t.Fatal(err)
	}
	got, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if msgs := got.Messages(); len(msgs) != 2 || msgs[0].ID != "msg_1" || msgs[1].ID != "msg_2" {
		t.Fatalf("messages = %+v", msgs)
	}
	if c, ok := got.Chain("chn_1"); !ok || c.State != api.ChainPaused {
		t.Fatalf("chain = %+v, %v", c, ok)
	}
}

// TestStoreMissing: a missing file is an empty store, not an error.
func TestStoreMissing(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "messages.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Messages()) != 0 || len(s.Chains()) != 0 {
		t.Fatalf("new store has %d messages, %d chains", len(s.Messages()), len(s.Chains()))
	}
}

// TestStoreCorrupt: a damaged file is refused, so the caller can keep it.
func TestStoreCorrupt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "messages.json")
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Fatal("Open accepted a damaged file")
	}
}

// TestStoreVersion: another format version is refused.
func TestStoreVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "messages.json")
	if err := os.WriteFile(path, []byte(`{"version":99}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); !errors.Is(err, ErrVersion) {
		t.Fatalf("Open = %v, want ErrVersion", err)
	}
}

// TestStoreRetention: each session keeps the newest MaxRetainedMessages.
func TestStoreRetention(t *testing.T) {
	path := filepath.Join(t.TempDir(), "messages.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < api.MaxRetainedMessages+5; i++ {
		if err := s.Put(msg("msg_"+strconv.Itoa(i), i)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	msgs := got.Messages()
	if len(msgs) != api.MaxRetainedMessages {
		t.Fatalf("kept %d messages, want %d", len(msgs), api.MaxRetainedMessages)
	}
	if msgs[0].ID != "msg_5" {
		t.Fatalf("oldest kept = %s, want msg_5", msgs[0].ID)
	}
}

// TestStoreUpdate: a message advances queued to delivered to acknowledged,
// does not go back, and rejected is final.
func TestStoreUpdate(t *testing.T) {
	s, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put(msg("msg_1", 0)); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.Update("msg_1", api.MessageDelivered, "", at(1)); !ok || err != nil {
		t.Fatalf("deliver: %v %v", ok, err)
	}
	if _, ok, err := s.Update("msg_1", api.MessageAcknowledged, "", at(2)); !ok || err != nil {
		t.Fatalf("acknowledge: %v %v", ok, err)
	}
	got, ok, err := s.Update("msg_1", api.MessageDelivered, "", at(3))
	if !ok || err != nil || got.State != api.MessageAcknowledged {
		t.Fatalf("downgrade = %+v, %v, %v", got, ok, err)
	}
	got, ok, err = s.Update("msg_1", api.MessageRejected, "no transport", at(4))
	if !ok || err != nil || got.State != api.MessageRejected || got.Reason != "no transport" {
		t.Fatalf("reject = %+v, %v, %v", got, ok, err)
	}
	if _, ok, err := s.Update("msg_missing", api.MessageDelivered, "", at(5)); ok || err != nil {
		t.Fatalf("missing update = %v, %v", ok, err)
	}
}

// TestStorePauseActive: a restart pauses active chains and keeps the
// paused ones as they were.
func TestStorePauseActive(t *testing.T) {
	s, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PutChain(api.AgentChain{ID: "chn_1", Session: "work", State: api.ChainActive, UpdatedAt: at(0)}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutChain(api.AgentChain{ID: "chn_2", Session: "work", State: api.ChainPaused, Reason: "limit", UpdatedAt: at(0)}); err != nil {
		t.Fatal(err)
	}
	if err := s.PauseActive("Snow restarted", at(1)); err != nil {
		t.Fatal(err)
	}
	c1, _ := s.Chain("chn_1")
	c2, _ := s.Chain("chn_2")
	if c1.State != api.ChainPaused || c1.Reason != "Snow restarted" {
		t.Fatalf("active chain = %+v", c1)
	}
	if c2.Reason != "limit" {
		t.Fatalf("paused chain = %+v", c2)
	}
}

// TestStoreChainKeptForMessage: a retained message keeps its chain.
func TestStoreChainKeptForMessage(t *testing.T) {
	s, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	// The message goes in first so the chain it names exists when the later
	// puts prune the log.
	m := msg("msg_1", 0)
	m.Chain = "chn_0"
	if err := s.Put(m); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < api.MaxRetainedChains+5; i++ {
		c := api.AgentChain{ID: "chn_" + strconv.Itoa(i), Session: "work", State: api.ChainPaused, CreatedAt: at(i), UpdatedAt: at(i)}
		if err := s.PutChain(c); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := s.Chain("chn_0"); !ok {
		t.Fatal("the chain a retained message names was pruned")
	}
}
