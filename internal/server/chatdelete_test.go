package server

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/apitest"
	"github.com/emmyfong/snow/internal/convstore"
	"github.com/emmyfong/snow/internal/store"
	"github.com/emmyfong/snow/pkg/api"
)

func TestConversationDeleteRefusesOpen(t *testing.T) {
	srv, _ := chatHistoryServer(t)
	c := connect(t, srv, 100, 30)
	pane := openChat(t, c)
	id := c.Chat(pane).Conversation
	c.Send(&api.ConversationDelete{RequestID: "1", ID: id})
	if e := nextError(t, c); e.Code != api.CodeCommandFailed || !strings.Contains(e.Message, "Close the chat first") {
		t.Fatalf("refusal: %+v", e)
	}
	if _, err := srv.opts.Chat.Store.Load(id); err != nil {
		t.Fatal(err)
	}
}

func TestConversationDeleteDropsFromSessions(t *testing.T) {
	srv, st := chatHistoryServer(t)
	c := connect(t, srv, 100, 30)
	openChat(t, c)
	if _, err := srv.CreateSession("other"); err != nil {
		t.Fatal(err)
	}
	id := writeHistoryChat(t, srv.opts.Chat.Store, "shared chat")
	if !srv.call(func(st *state) {
		for _, sess := range st.sessions {
			sess.noteChat(id)
			st.save(sess)
		}
	}) {
		t.Fatal("server stopped")
	}
	for _, name := range []string{"work", "other"} {
		saved(t, st, name, func(s store.Snapshot) bool { return slices.Contains(s.Chats, id) })
	}
	deleteConversation(t, c, id)
	for _, name := range []string{"work", "other"} {
		saved(t, st, name, func(s store.Snapshot) bool { return !slices.Contains(s.Chats, id) })
	}
	if _, err := srv.opts.Chat.Store.Load(id); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted chat: %v", err)
	}
}

func TestConversationDeleteKeepsClaudeTranscript(t *testing.T) {
	srv, _ := chatHistoryServer(t)
	c := connect(t, srv, 100, 30)
	pane := openChat(t, c)
	transcript := filepath.Join(t.TempDir(), "claude.jsonl")
	if err := os.WriteFile(transcript, []byte("Claude transcript\n"), 0600); err != nil {
		t.Fatal(err)
	}
	w, err := srv.opts.Chat.Store.Create(convstore.Meta{
		Runtime: &convstore.RuntimeMeta{Kind: "claude-code", Connection: "local"},
	})
	if err != nil {
		t.Fatal(err)
	}
	id := w.ID()
	err = w.Append(&convstore.RuntimeEvent{Session: transcript, User: "transcript", Display: []byte("{}")})
	if closeErr := w.Close(); err != nil || closeErr != nil {
		t.Fatalf("save chat: %v, close: %v", err, closeErr)
	}
	c.Send(&api.ConversationListRequest{Pane: pane, Scope: api.ConversationScopeAll})
	list := waitConversations(t, c, func(l *api.ConversationList) bool { return l.All })
	if len(list.Items) != 1 || list.Items[0].ID != id || list.Items[0].Runtime != "claude-code" {
		t.Fatalf("runtime chat list: %+v", list)
	}
	deleteConversation(t, c, id)
	if b, err := os.ReadFile(transcript); err != nil || string(b) != "Claude transcript\n" {
		t.Fatalf("runtime transcript: %q, %v", b, err)
	}
}

func deleteConversation(t *testing.T, c *apitest.Client, id string) {
	t.Helper()
	c.Send(&api.ConversationDelete{RequestID: "delete", ID: id})
	deadline := time.Now().Add(apitest.Wait)
	for time.Now().Before(deadline) {
		m, _ := c.Next(100 * time.Millisecond)
		switch msg := m.(type) {
		case *api.ConversationDeleted:
			if msg.RequestID != "delete" || msg.ID != id {
				t.Fatalf("delete reply: %+v", msg)
			}
			return
		case *api.Error:
			t.Fatalf("delete failed: %+v", msg)
		}
	}
	t.Fatal("no delete reply")
}
