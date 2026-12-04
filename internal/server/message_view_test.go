package server

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/tool"
	"github.com/emmyfong/snow/pkg/api"
)

// TestMessageLogRestart: the message log, with each state and reason, is
// rebuilt from the saved records after a restart, so the board shows what
// the user saw before it.
func TestMessageLogRestart(t *testing.T) {
	sessions := t.TempDir()
	dir := filepath.Join(t.TempDir(), "conversations")
	opts, _, _ := chatOptionsIn(t, dir)
	opts.SessionsDir = sessions
	opts.saveDelay = 20 * time.Millisecond
	s := New(opts)
	t.Cleanup(s.Close)
	c := connect(t, s, 100, 30)
	_, _, from, to := twoChats(t, c)
	waitPeers(t, s, from)
	ctx := context.Background()
	queued, err := s.messages.Send(ctx, from, to, "parser", "take a look")
	if err != nil {
		t.Fatal(err)
	}
	waitMessages(t, s, func(msgs []api.AgentMessage) bool { return len(msgs) == 1 })
	stopWithSavedChats(t, s)

	opts2, _, _ := chatOptionsIn(t, dir)
	opts2.SessionsDir = sessions
	opts2.saveDelay = 20 * time.Millisecond
	s2 := New(opts2)
	t.Cleanup(s2.Close)
	viewer := connect(t, s2, 120, 40)
	eventually(t, "the restored log on the wire", func() bool {
		drain(t, viewer, 20*time.Millisecond)
		got := viewer.Messages()
		return len(got) == 1 && got[0].ID == queued.ID && got[0].Task == "parser"
	})
	msgs, chains := messageLog(t, s2)
	if len(msgs) != 1 || msgs[0].ID != queued.ID || msgs[0].State != api.MessageQueued || msgs[0].Task != "parser" || msgs[0].Text != "take a look" {
		t.Fatalf("messages after restart = %+v", msgs)
	}
	if len(chains) != 1 || chains[0].ID != msgs[0].Chain {
		t.Fatalf("chains after restart = %+v, want the message's chain", chains)
	}
}

// TestReadMessageDoesNotWake: a client that opens the board reads the
// message log. Reading starts no turn, and a queued message stays queued.
func TestReadMessageDoesNotWake(t *testing.T) {
	opts, fake, _ := chatOptions(t)
	opts.Chat.Tools = tool.Builtin()
	s := New(opts)
	t.Cleanup(s.Close)
	c := connect(t, s, 100, 30)
	_, toPane, from, to := twoChats(t, c)
	waitPeers(t, s, from)
	if _, err := s.messages.Send(context.Background(), from, to, "", "look at this"); err != nil {
		t.Fatal(err)
	}
	waitMessages(t, s, func(msgs []api.AgentMessage) bool { return len(msgs) == 1 })

	viewer := connect(t, s, 120, 40)
	eventually(t, "the viewer to receive the queued message", func() bool {
		drain(t, viewer, 20*time.Millisecond)
		return len(viewer.Messages()) == 1 && viewer.Messages()[0].State == api.MessageQueued
	})
	drain(t, c, 300*time.Millisecond)
	if snap := c.Chat(toPane); snap.Running || len(snap.Entries) != 0 {
		t.Fatalf("viewing the log started a turn: %+v", snap)
	}
	if n := len(fake.Requests()); n != 0 {
		t.Fatalf("viewing the log sent %d model requests", n)
	}
	msgs, _ := messageLog(t, s)
	if msgs[0].State != api.MessageQueued {
		t.Fatalf("viewing the log moved the message to %q", msgs[0].State)
	}
}

// TestAgentListFitsOneFrame: the agent list carries the messages of every
// running session. A worst-case log, with text that JSON escapes, must still
// encode inside one frame, or every client disconnects.
func TestAgentListFitsOneFrame(t *testing.T) {
	st := &state{sessions: map[string]*session{"work": {}}}
	text := strings.Repeat(`"`, api.MaxMessageText)
	for range api.MaxRetainedMessages {
		st.messages = append(st.messages, api.AgentMessage{
			ID: "msg_1", Session: "work", Sender: "a", Recipient: "b",
			Text: text, Task: strings.Repeat(`"`, api.MaxMessageTask), State: api.MessageQueued,
		})
	}
	msgs, chains := st.runningMessages()
	if len(msgs) > api.MaxBoardMessages {
		t.Fatalf("the list carries %d messages, want at most %d", len(msgs), api.MaxBoardMessages)
	}
	raw, err := json.Marshal(api.AgentList{Messages: msgs, Chains: chains})
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) >= api.MaxFrameSize {
		t.Fatalf("the agent list is %d bytes, over the %d frame limit", len(raw), api.MaxFrameSize)
	}
}
