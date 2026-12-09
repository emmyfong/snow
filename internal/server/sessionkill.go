package server

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/emmyfong/snow/internal/convstore"
	"github.com/emmyfong/snow/pkg/api"
)

func (s *Server) killRequest(c *client, m *api.KillSession) {
	if err := m.Validate(); err != nil {
		s.refuse(c, api.CodeBadCommand, err)
		return
	}
	var ids []string
	if !s.call(func(st *state) {
		sess := st.sessions[m.Session]
		if sess != nil && sess.otherViewerEdits(c) {
			st.enqueue(c, &api.Error{Code: api.CodeCommandFailed, Message: errOtherViewerEdits.Error()})
			return
		}
		if err := st.killSession(m.Session); err != nil {
			st.enqueue(c, &api.Error{Code: api.CodeCommandFailed, Message: err.Error()})
			return
		}
		if m.DeleteChats && sess != nil {
			ids = slices.Clone(sess.chats)
		}
	}) || len(ids) == 0 || s.opts.Chat == nil {
		return
	}
	s.deleteSessionChats(c, ids)
}

func (s *Server) deleteSessionChats(c *client, ids []string) {
	// The pane closes have all started. Give them one deadline to release
	// their writers before removing any file that they still hold.
	ctx, cancel := context.WithTimeout(context.Background(), releaseWait)
	defer cancel()
	var kept, failed int
	var firstErr error
	for _, id := range ids {
		s.awaitReleaseUntil(ctx, id)
		var shared bool
		if !s.call(func(st *state) { shared = st.chatShared(id) }) {
			return
		}
		if shared {
			kept++
			continue
		}
		err := s.opts.Chat.Store.Delete(id)
		if errors.Is(err, convstore.ErrInUse) {
			// A new pane may have acquired the writer since the check.
			if !s.call(func(st *state) { shared = st.chatShared(id) }) {
				return
			}
			if shared {
				kept++
				continue
			}
		}
		if err != nil && !errors.Is(err, convstore.ErrNotFound) {
			failed++
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	if kept > 0 {
		chats := "chats"
		if kept == 1 {
			chats = "chat"
		}
		s.reply(c, &api.Error{Code: api.CodeNotice, Message: fmt.Sprintf("Kept %d %s that another session uses.", kept, chats)})
	}
	if failed > 0 {
		s.refuse(c, api.CodeCommandFailed, fmt.Errorf("could not delete %d chat files: %w", failed, firstErr))
	}
}

func (st *state) chatShared(id string) bool {
	for _, sess := range st.sessions {
		if slices.Contains(sess.chats, id) {
			return true
		}
	}
	for _, info := range st.saved {
		if slices.Contains(info.Chats, id) {
			return true
		}
	}
	return st.chatOpen(id)
}
