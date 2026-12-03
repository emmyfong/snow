package tool

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/emmyfong/snow/pkg/api"
)

// fakeMessages records what send_message and list_agents pass on.
type fakeMessages struct {
	sent  []string
	peers []Peer
	err   error
}

func (f *fakeMessages) Send(_ context.Context, from, to, task, text string) (MessageReceipt, error) {
	f.sent = append(f.sent, from+"|"+to+"|"+task+"|"+text)
	if f.err != nil {
		return MessageReceipt{}, f.err
	}
	return MessageReceipt{ID: "msg-1", State: "queued"}, nil
}

func (f *fakeMessages) Peers(_ context.Context, _ string) ([]Peer, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.peers, nil
}

func TestSendMessageRejectsBadInput(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"no recipient", `{"text":"hi"}`, "no recipient"},
		{"blank text", `{"recipient":"a","text":"   "}`, "the message is empty"},
		{"long text", `{"recipient":"a","text":"` + strings.Repeat("x", api.MaxMessageText+1) + `"}`, "characters"},
		{"long task", `{"recipient":"a","text":"hi","task":"` + strings.Repeat("x", api.MaxMessageTask+1) + `"}`, "the task is over"},
		{"nul byte", `{"recipient":"a","text":"a\u0000b"}`, "NUL"},
		{"sender from model", `{"recipient":"a","text":"hi","sender":"agent-x"}`, "bad input"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeMessages{}
			r := Builtin().Call(context.Background(), Env{Sender: "me", Messages: f}, "send_message", json.RawMessage(tt.in), nil)
			if !r.IsError || !strings.Contains(r.Content, tt.want) {
				t.Fatalf("result = %+v, want an error with %q", r, tt.want)
			}
			if len(f.sent) != 0 {
				t.Fatalf("sent %v; a bad message must not reach the store", f.sent)
			}
		})
	}
}

func TestSendMessageUsesSenderFromEnv(t *testing.T) {
	f := &fakeMessages{}
	in := `{"recipient":" agent-b ","text":" look at the parser ","task":" parser "}`
	r := Builtin().Call(context.Background(), Env{Sender: "agent-a", Messages: f}, "send_message", json.RawMessage(in), nil)
	if r.IsError || r.Content != "Message msg-1 is queued." {
		t.Fatalf("result = %+v", r)
	}
	if want := "agent-a|agent-b|parser|look at the parser"; len(f.sent) != 1 || f.sent[0] != want {
		t.Fatalf("sent %v, want %q", f.sent, want)
	}
}

func TestSendMessageReportsSendError(t *testing.T) {
	f := &fakeMessages{err: errors.New("no agent with ID \"x\"")}
	r := Builtin().Call(context.Background(), Env{Sender: "me", Messages: f}, "send_message", json.RawMessage(`{"recipient":"x","text":"hi"}`), nil)
	if !r.IsError || !strings.Contains(r.Content, "no agent with ID") {
		t.Fatalf("result = %+v", r)
	}
}

func TestMessagingToolsNeedAMessenger(t *testing.T) {
	for _, name := range []string{"send_message", "list_agents"} {
		r := Builtin().Call(context.Background(), Env{Sender: "me"}, name, json.RawMessage(`{"recipient":"a","text":"hi"}`), nil)
		if !r.IsError || !strings.Contains(r.Content, ErrNoMessages.Error()) {
			t.Fatalf("%s: result = %+v, want ErrNoMessages", name, r)
		}
		r = Builtin().Call(context.Background(), Env{Messages: &fakeMessages{}}, name, json.RawMessage(`{"recipient":"a","text":"hi"}`), nil)
		if !r.IsError || !strings.Contains(r.Content, ErrNoMessages.Error()) {
			t.Fatalf("%s without a sender: result = %+v, want ErrNoMessages", name, r)
		}
	}
}

func TestListAgents(t *testing.T) {
	f := &fakeMessages{}
	r := Builtin().Call(context.Background(), Env{Sender: "me", Messages: f}, "list_agents", json.RawMessage(`{}`), nil)
	if r.IsError || r.Content != "No other agents are in this session." {
		t.Fatalf("empty list: %+v", r)
	}
	f.peers = []Peer{
		{ID: "agent-b", Name: "parser", Kind: "chat", Folder: "/work/parser", Receives: true},
		{ID: "agent-c", Name: "term", Kind: "terminal", Receives: false, Reason: "a terminal agent cannot receive a message"},
	}
	r = Builtin().Call(context.Background(), Env{Sender: "me", Messages: f}, "list_agents", json.RawMessage(`{}`), nil)
	for _, want := range []string{"agent-b  parser  chat  /work/parser", "agent-c  term  terminal  cannot receive: a terminal agent cannot receive a message"} {
		if r.IsError || !strings.Contains(r.Content, want) {
			t.Fatalf("result = %+v, want a line %q", r, want)
		}
	}
}
