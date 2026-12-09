package server

import (
	"errors"
	"os"
	"testing"

	"github.com/emmyfong/snow/internal/apitest"
	"github.com/emmyfong/snow/internal/convstore"
	"github.com/emmyfong/snow/internal/store"
	"github.com/emmyfong/snow/pkg/api"
)

func TestKillDeletesChats(t *testing.T) {
	srv, _ := chatHistoryServer(t)
	c := connect(t, srv, 100, 30)
	pane := openChat(t, c)
	id := c.Chat(pane).Conversation
	old := writeHistoryChat(t, srv.opts.Chat.Store, "closed chat")
	srv.call(func(st *state) { st.sessions["work"].noteChat(old) })
	c.Send(&api.KillSession{Session: "work", DeleteChats: true})
	if msg := nextError(t, c); msg.Code != api.CodeSessionEnded {
		t.Fatalf("kill: %+v", msg)
	}
	// The connection reads this request after the cleanup. Opening the chat
	// file before then can block deletion on Windows.
	c.Send(&api.EnvironmentListRequest{RequestID: "after-kill"})
	list, problem := apitest.Reply[*api.EnvironmentList](c)
	if problem != nil || list.RequestID != "after-kill" {
		t.Fatalf("after kill: reply %+v, problem %+v", list, problem)
	}
	for _, id := range []string{id, old} {
		if _, err := srv.opts.Chat.Store.Load(id); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("chat %s was not deleted: %v", id, err)
		}
	}
}

func TestKillKeepsSharedChats(t *testing.T) {
	srv, _ := chatHistoryServer(t)
	c := connect(t, srv, 100, 30)
	openChat(t, c)
	if _, err := srv.CreateSession("other"); err != nil {
		t.Fatal(err)
	}
	id := writeHistoryChat(t, srv.opts.Chat.Store, "used by two sessions")
	srv.call(func(st *state) {
		st.sessions["work"].noteChat(id)
		st.sessions["other"].noteChat(id)
	})
	c.Send(&api.KillSession{Session: "work", DeleteChats: true})
	if msg := nextError(t, c); msg.Code != api.CodeSessionEnded {
		t.Fatalf("kill: %+v", msg)
	}
	if msg := nextError(t, c); msg.Code != api.CodeNotice || msg.Message != "Kept 1 chat that another session uses." {
		t.Fatalf("notice: %+v", msg)
	}
	assertChatKept(t, srv.opts.Chat.Store, id)
}

func TestKillKeepsSavedSessionChats(t *testing.T) {
	opts, _, chats := chatOptions(t, reply("ok"))
	opts.SessionsDir = t.TempDir()
	st, err := store.Open(opts.SessionsDir)
	if err != nil {
		t.Fatal(err)
	}
	history := writeHistoryChat(t, chats, "shared saved history")
	legacy := writeHistoryChat(t, chats, "shared saved pane")
	if err := st.Save(store.Snapshot{Name: "offline", Chats: []string{history},
		Windows: []store.Window{{Index: 1, Panes: []store.Pane{{ID: 1, Kind: store.KindChat, Conversation: legacy}}}},
	}); err != nil {
		t.Fatal(err)
	}
	srv := New(opts)
	t.Cleanup(srv.Close)
	c := connect(t, srv, 100, 30)
	openChat(t, c)
	srv.call(func(st *state) {
		st.sessions["work"].noteChat(history)
		st.sessions["work"].noteChat(legacy)
	})
	c.Send(&api.KillSession{Session: "work", DeleteChats: true})
	if msg := nextError(t, c); msg.Code != api.CodeSessionEnded {
		t.Fatalf("kill: %+v", msg)
	}
	if msg := nextError(t, c); msg.Code != api.CodeNotice || msg.Message != "Kept 2 chats that another session uses." {
		t.Fatalf("notice: %+v", msg)
	}
	assertChatKept(t, chats, history)
	assertChatKept(t, chats, legacy)
}

func TestKillWithoutDeleteKeepsChats(t *testing.T) {
	srv, _ := chatHistoryServer(t)
	c := connect(t, srv, 100, 30)
	pane := openChat(t, c)
	id := c.Chat(pane).Conversation
	c.Send(&api.KillSession{Session: "work"})
	if msg := nextError(t, c); msg.Code != api.CodeSessionEnded {
		t.Fatalf("kill: %+v", msg)
	}
	assertChatKept(t, srv.opts.Chat.Store, id)
}

func assertChatKept(t *testing.T, chats *convstore.Store, id string) {
	t.Helper()
	if _, err := chats.Load(id); err != nil {
		t.Fatal(err)
	}
}
