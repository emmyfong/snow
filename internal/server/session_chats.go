package server

import (
	"slices"
	"time"
)

const maxSessionChats = 500

func (st *state) notePaneChat(sess *session, p *pane) {
	if p.chat == nil {
		return
	}
	count := len(sess.chats)
	sess.noteChat(p.chat.snap.Conversation)
	if len(sess.chats) != count && st.sessions[sess.name] == sess {
		st.sessionsChanged()
	}
}

func (sess *session) noteChat(id string) {
	if id == "" {
		return
	}
	if sess.chatOpened == nil {
		sess.chatOpened = make(map[string]time.Time)
	}
	sess.chatOpened[id] = time.Now()
	if i := slices.Index(sess.chats, id); i >= 0 {
		copy(sess.chats[1:i+1], sess.chats[:i])
		sess.chats[0] = id
		return
	}
	if len(sess.chats) == maxSessionChats {
		delete(sess.chatOpened, sess.chats[maxSessionChats-1])
		sess.chats = sess.chats[:maxSessionChats-1]
	}
	sess.chats = slices.Insert(sess.chats, 0, id)
}
