package server

import (
	"slices"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/convstore"
	"github.com/emmyfong/snow/internal/store"
	"github.com/emmyfong/snow/pkg/api"
)

func writeHistoryChat(t *testing.T, chats *convstore.Store, title string) string {
	t.Helper()
	w, err := chats.Create(convstore.Meta{Model: chatModel, Created: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	id := w.ID()
	err = w.Append(&convstore.User{At: time.Now(), Text: title})
	closeErr := w.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("save chat: %v, close: %v", err, closeErr)
	}
	return id
}

func TestListConversationsSessionScope(t *testing.T) {
	srv, _ := chatHistoryServer(t)
	c := connect(t, srv, 100, 30)
	pane := openChat(t, c)
	first := writeHistoryChat(t, srv.opts.Chat.Store, "first")
	second := writeHistoryChat(t, srv.opts.Chat.Store, "second")
	other := writeHistoryChat(t, srv.opts.Chat.Store, "another session")
	if !srv.call(func(st *state) {
		sess := st.sessions["work"]
		sess.noteChat(second)
		sess.noteChat("missing-chat")
		sess.noteChat(first)
		st.saved["other"] = store.Info{Name: "other", Chats: []string{other}}
	}) {
		t.Fatal("server stopped")
	}
	c.Send(&api.ConversationListRequest{Pane: pane, Scope: api.ConversationScopeSession})
	list := waitConversations(t, c, func(l *api.ConversationList) bool { return l.Scope == api.ConversationScopeSession })
	got := make([]string, 0, len(list.Items))
	for _, item := range list.Items {
		got = append(got, item.ID)
	}
	if !slices.Equal(got, []string{first, second}) {
		t.Fatalf("session chats %v, want [%s %s]", got, first, second)
	}
}

func TestConversationInfoSession(t *testing.T) {
	srv, _ := chatHistoryServer(t)
	c := connect(t, srv, 100, 30)
	pane := openChat(t, c)
	running := writeHistoryChat(t, srv.opts.Chat.Store, "running")
	stored := writeHistoryChat(t, srv.opts.Chat.Store, "saved")
	orphan := writeHistoryChat(t, srv.opts.Chat.Store, "orphan")
	if !srv.call(func(st *state) {
		st.sessions["work"].noteChat(running)
		st.saved["older"] = store.Info{Saved: time.Now().Add(-time.Hour), Chats: []string{stored}}
		st.saved["newer"] = store.Info{Saved: time.Now(), Chats: []string{running, stored}}
	}) {
		t.Fatal("server stopped")
	}
	c.Send(&api.ConversationListRequest{Pane: pane, Scope: api.ConversationScopeAll})
	list := waitConversations(t, c, func(l *api.ConversationList) bool { return l.Scope == api.ConversationScopeAll })
	want := map[string]string{running: "work", stored: "newer", orphan: ""}
	for _, item := range list.Items {
		name, ok := want[item.ID]
		if !ok || name != item.Session {
			t.Errorf("chat %s from %q, want %q", item.ID, item.Session, name)
		}
		delete(want, item.ID)
	}
	if len(want) != 0 {
		t.Fatalf("missing chats: %v", want)
	}
}
