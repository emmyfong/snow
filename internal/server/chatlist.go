package server

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/emmyfong/snow/internal/convstore"
	"github.com/emmyfong/snow/pkg/api"
)

// Bounds on a conversation list, so it always fits a frame: a title, folder,
// or error is cut to maxListText characters, and items stop at listBudget
// bytes, newest first. A variable so a test can shrink it.
const (
	maxListText  = 200
	maxListModel = 80
)

var listBudget = snapshotBudget

// cutRunes returns s cut to at most n characters, with an ellipsis.
func cutRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// conversations answers a ConversationListRequest with the past
// conversations of the pane's folder, or of every folder. It runs on c's
// reader goroutine: reading the conversation folder takes disk time the
// model goroutine must not spend.
func (s *Server) conversations(c *client, req *api.ConversationListRequest) {
	if err := req.Validate(); err != nil {
		s.refuse(c, api.CodeBadCommand, err)
		return
	}
	o := s.opts.Chat
	if o == nil {
		s.refuse(c, api.CodeCommandFailed, ErrNoChat)
		return
	}
	scope := req.EffectiveScope()
	var folder, profile string
	var found bool
	var ids []string
	var owners map[string]chatOwner
	open := make(map[string]bool)
	s.call(func(st *state) {
		if p := st.paneOf(c, req.Pane); p != nil && p.chat != nil {
			folder, profile, found = p.chat.folder, p.chat.profile, true
		}
		if scope == api.ConversationScopeSession {
			if sess := st.sessions[c.session]; sess != nil {
				ids = slices.Clone(sess.chats)
			} else {
				scope = api.ConversationScopeFolder
			}
		}
		st.eachOpenChat(func(_ *session, p *chatPane) {
			open[p.snap.Conversation] = true
		})
		owners = st.conversationOwners()
	})
	if !found {
		s.refuse(c, api.CodeCommandFailed, fmt.Errorf("no chat in pane %d", req.Pane))
		return
	}
	var entries []convstore.Entry
	var err error
	switch scope {
	case api.ConversationScopeSession:
		entries, err = o.Store.ListIDs(ids)
	case api.ConversationScopeAll:
		entries, err = o.Store.ListAll()
	default:
		entries, err = o.Store.List(folder, profile)
	}
	if err != nil {
		s.refuse(c, api.CodeCommandFailed, err)
		return
	}
	// A chat with no message yet is not a conversation to pick up: every new
	// session and /new makes one. A file that cannot be read stays, so the
	// user can see it.
	entries = slices.DeleteFunc(entries, func(e convstore.Entry) bool { return e.Err == nil && e.Turns == 0 })
	list := &api.ConversationList{Pane: req.Pane, All: scope == api.ConversationScopeAll, Items: make([]api.ConversationInfo, 0, len(entries))}
	if req.Scope != "" {
		list.Scope = scope
	}
	size := 0
	for _, e := range entries {
		it := api.ConversationInfo{
			ID: e.ID, Session: cutRunes(owners[e.ID].name, maxListText), Title: cutRunes(e.Title, maxListText), Folder: cutRunes(e.Folder, maxListText),
			Runtime: cutRunes(e.Runtime, maxListModel), Model: cutRunes(e.Model, maxListModel),
			LastActivity: e.LastActivity, Turns: e.Turns, Open: open[e.ID],
		}
		if e.Err != nil {
			it.Err = cutRunes(e.Err.Error(), maxListText)
		}
		b, err := json.Marshal(it)
		if err != nil || size+len(b)+1 > listBudget {
			break
		}
		size += len(b) + 1
		list.Items = append(list.Items, it)
	}
	list.Truncated = len(entries) - len(list.Items)
	s.reply(c, list)
}

type chatOwner struct {
	name    string
	at      time.Time
	running bool
}

func (st *state) conversationOwners() map[string]chatOwner {
	owners := make(map[string]chatOwner)
	add := func(id string, cur chatOwner) {
		old := owners[id]
		if old.name == "" || (cur.running && !old.running) ||
			(cur.running == old.running && (cur.at.After(old.at) || cur.at.Equal(old.at) && cur.name < old.name)) {
			owners[id] = cur
		}
	}
	for name, saved := range st.saved {
		if st.sessions[name] == nil {
			for _, id := range saved.Chats {
				add(id, chatOwner{name: name, at: saved.Saved})
			}
		}
	}
	for name, sess := range st.sessions {
		for _, id := range sess.chats {
			add(id, chatOwner{name: name, at: sess.chatOpened[id], running: true})
		}
	}
	return owners
}

func (st *state) eachOpenChat(f func(*session, *chatPane)) {
	for _, sess := range st.sessions {
		for _, w := range sess.windows {
			for _, p := range w.panes {
				if p.chat != nil {
					f(sess, p.chat)
				}
			}
		}
	}
}
