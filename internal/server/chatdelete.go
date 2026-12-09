package server

import (
	"errors"
	"slices"

	"github.com/emmyfong/snow/internal/convstore"
	"github.com/emmyfong/snow/pkg/api"
)

func (s *Server) conversationDelete(c *client, req *api.ConversationDelete) {
	if err := req.Validate(); err != nil {
		s.refuse(c, api.CodeBadCommand, err)
		return
	}
	if err := convstore.CheckID(req.ID); err != nil {
		s.refuse(c, api.CodeBadCommand, err)
		return
	}
	if s.opts.Chat == nil {
		s.refuse(c, api.CodeCommandFailed, ErrNoChat)
		return
	}
	var open bool
	if !s.call(func(st *state) { open = st.chatOpen(req.ID) }) {
		return
	}
	if open {
		s.rejectOpenChat(c)
		return
	}
	s.awaitRelease(req.ID)
	if err := s.opts.Chat.Store.Delete(req.ID); err != nil {
		if errors.Is(err, convstore.ErrInUse) {
			s.rejectOpenChat(c)
		} else {
			s.refuse(c, api.CodeCommandFailed, err)
		}
		return
	}
	s.call(func(st *state) {
		st.forgetChat(req.ID)
		st.enqueue(c, &api.ConversationDeleted{RequestID: req.RequestID, ID: req.ID})
	})
}

func (s *Server) rejectOpenChat(c *client) {
	s.reply(c, &api.Error{Code: api.CodeCommandFailed, Message: "Close the chat first."})
}

func (st *state) chatOpen(id string) bool {
	open := false
	st.eachOpenChat(func(_ *session, p *chatPane) {
		open = open || p.snap.Conversation == id
	})
	return open
}

func (st *state) forgetChat(id string) {
	var changed bool
	needsSave := make(map[*session]bool)
	st.eachOpenChat(func(sess *session, p *chatPane) {
		if p.kept == id {
			p.kept = ""
			needsSave[sess] = true
		}
	})
	for _, sess := range st.sessions {
		if i := slices.Index(sess.chats, id); i >= 0 {
			sess.chats = slices.Delete(sess.chats, i, i+1)
			delete(sess.chatOpened, id)
			changed = true
			needsSave[sess] = true
		}
	}
	for sess := range needsSave {
		st.save(sess)
	}
	if changed {
		st.sessionsChanged()
	}
}
