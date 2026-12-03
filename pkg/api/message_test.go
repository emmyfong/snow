package api

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// TestCommandValidateMessageOps: the message ops need the message or the
// chain they act on.
func TestCommandValidateMessageOps(t *testing.T) {
	tests := []struct {
		name string
		cmd  Command
		ok   bool
	}{
		{"deliver with a message", Command{Op: OpDeliverMessage, Args: map[string]string{ArgMessage: "msg_1"}}, true},
		{"deliver without a message", Command{Op: OpDeliverMessage}, false},
		{"resume with a chain", Command{Op: OpResumeChain, Args: map[string]string{ArgChain: "chn_1"}}, true},
		{"resume without a chain", Command{Op: OpResumeChain}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cmd.Validate()
			if tt.ok && err != nil {
				t.Fatalf("Validate = %v, want nil", err)
			}
			if !tt.ok && !errors.Is(err, ErrInvalidCommand) {
				t.Fatalf("Validate = %v, want ErrInvalidCommand", err)
			}
		})
	}
}

// TestAgentChainLimit: a chain may start an automatic turn while it has
// turns left, and a zero limit means MaxChainTurns.
func TestAgentChainLimit(t *testing.T) {
	tests := []struct {
		name  string
		chain AgentChain
		can   bool
		limit int
	}{
		{"new active chain", AgentChain{State: ChainActive}, true, MaxChainTurns},
		{"at the default limit", AgentChain{State: ChainActive, AutoTurns: MaxChainTurns}, false, MaxChainTurns},
		{"under a set limit", AgentChain{State: ChainActive, AutoTurns: 1, Limit: 3}, true, 3},
		{"at a set limit", AgentChain{State: ChainActive, AutoTurns: 3, Limit: 3}, false, 3},
		{"paused chain", AgentChain{State: ChainPaused}, false, MaxChainTurns},
		{"ended chain", AgentChain{State: ChainEnded}, false, MaxChainTurns},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.chain.CanAuto(); got != tt.can {
				t.Fatalf("CanAuto = %v, want %v", got, tt.can)
			}
			if got := tt.chain.LimitOr(); got != tt.limit {
				t.Fatalf("LimitOr = %d, want %d", got, tt.limit)
			}
		})
	}
}

// TestAgentMessageRejected: only a rejected message is settled for good.
func TestAgentMessageRejected(t *testing.T) {
	for _, state := range []string{MessageQueued, MessageDelivered, MessageAcknowledged, MessageUnknown, MessageRejected} {
		m := AgentMessage{State: state}
		if got, want := m.Rejected(), state == MessageRejected; got != want {
			t.Fatalf("Rejected() in state %q = %v, want %v", state, got, want)
		}
	}
}

// TestAgentMessageJSON: a message survives a round trip with its state,
// chain, and reason, so the saved log reads back the same.
func TestAgentMessageJSON(t *testing.T) {
	at := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	in := AgentMessage{ID: "msg_1", Session: "work", Chain: "chn_1", Sender: "a", Recipient: "b",
		Task: "review", Text: "look", State: MessageRejected, Reason: "gone", Auto: true, CreatedAt: at, UpdatedAt: at}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out AgentMessage
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Fatalf("round trip = %+v, want %+v", out, in)
	}
}
