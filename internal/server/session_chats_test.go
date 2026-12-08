package server

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/store"
	"github.com/emmyfong/snow/pkg/api"
)

func TestSessionChatsCap(t *testing.T) {
	sess := &session{}
	for i := range maxSessionChats + 1 {
		sess.noteChat(strconv.Itoa(i))
	}
	if len(sess.chats) != maxSessionChats || sess.chats[0] != strconv.Itoa(maxSessionChats) || slices.Contains(sess.chats, "0") {
		t.Fatalf("chat history has %d entries, first %q, contains oldest %v", len(sess.chats), sess.chats[0], slices.Contains(sess.chats, "0"))
	}
	sess.noteChat("1")
	if len(sess.chats) != maxSessionChats || sess.chats[0] != "1" || slices.Contains(sess.chats[1:], "1") {
		t.Fatal("reopening a chat did not move its only entry to the front")
	}
}

func chatHistoryServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	opts, _, _ := chatOptions(t, reply("remembered"))
	opts.SessionsDir = t.TempDir()
	opts.saveDelay = 10 * time.Millisecond
	srv := New(opts)
	t.Cleanup(srv.Close)
	st, err := store.Open(opts.SessionsDir)
	if err != nil {
		t.Fatal(err)
	}
	return srv, st
}

func TestSessionNotesChats(t *testing.T) {
	srv, st := chatHistoryServer(t)
	c := connect(t, srv, 100, 30)
	watcher := connect(t, srv, 100, 30)
	first := openChat(t, c)
	old := c.Chat(first).Conversation
	waitCount := func(count int) {
		t.Helper()
		nextList(t, watcher, func(list *api.SessionList) bool {
			return slices.ContainsFunc(list.Sessions, func(sess api.SessionInfo) bool {
				return sess.Name == "work" && sess.Chats == count
			})
		})
	}
	waitCount(1)
	say(c, first, "remember this chat")
	c.WaitChat(first, func(s *api.ChatSnapshot) bool { return idle(s) && lastReply(s) == "remembered" })
	chatInputOf(c, first, api.ChatInputNew, nil)
	fresh := c.WaitChat(first, func(s *api.ChatSnapshot) bool { return s.Conversation != old }).Conversation
	waitCount(2)
	saved(t, st, "work", func(s store.Snapshot) bool { return slices.Equal(s.Chats, []string{fresh, old}) })
	chatInputOf(c, first, api.ChatInputResume, func(in *api.ChatInput) { in.Conversation = old })
	c.WaitChat(first, func(s *api.ChatSnapshot) bool { return s.Conversation == old })
	second := openSecondChat(t, c, first)
	now := c.Chat(second).Conversation
	waitCount(3)
	want := []string{now, old, fresh}
	saved(t, st, "work", func(s store.Snapshot) bool { return slices.Equal(s.Chats, want) })

	stopBySignal(srv)
	restored := New(srv.opts)
	t.Cleanup(restored.Close)
	viewer := connect(t, restored, 100, 30)
	viewer.Send(&api.Attach{Session: "work"})
	nextLayout(t, viewer, func(l *api.Layout) bool { return l.Session == "work" })
	var got []string
	restored.call(func(st *state) { got = slices.Clone(st.sessions["work"].chats) })
	if !slices.Equal(got, want) {
		t.Fatalf("restored history %v, want %v", got, want)
	}
}

func TestSessionNotesRuntimeChat(t *testing.T) {
	opts, _, _ := chatOptions(t)
	opts.Chat.Runtime = runtimeOptions(t, "conversation")
	opts.SessionsDir = t.TempDir()
	opts.saveDelay = 10 * time.Millisecond
	srv := New(opts)
	t.Cleanup(srv.Close)
	st := openStore(t, opts.SessionsDir)
	c := connect(t, srv, 100, 30)
	pane := openChat(t, c)
	old := c.Chat(pane).Conversation
	runtime := useTestRuntime(t, srv, c, pane)
	saved(t, st, "work", func(s store.Snapshot) bool {
		return slices.Equal(s.Chats, []string{runtime.Conversation, old})
	})
}

func TestRenameKeepsChats(t *testing.T) {
	srv, st := chatHistoryServer(t)
	c := connect(t, srv, 80, 24)
	pane := openChat(t, c)
	id := c.Chat(pane).Conversation
	saved(t, st, "work", func(s store.Snapshot) bool { return slices.Equal(s.Chats, []string{id}) })
	c.Send(&api.RenameSession{Session: "work", Name: "renamed"})
	saved(t, st, "renamed", func(s store.Snapshot) bool { return slices.Equal(s.Chats, []string{id}) })
}
