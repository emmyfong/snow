package server

import "slices"

const maxSessionChats = 500

func (sess *session) notePaneChat(p *pane) {
	if p.chat != nil {
		sess.noteChat(p.chat.snap.Conversation)
	}
}

func (sess *session) noteChat(id string) {
	if id == "" {
		return
	}
	if i := slices.Index(sess.chats, id); i >= 0 {
		copy(sess.chats[1:i+1], sess.chats[:i])
		sess.chats[0] = id
		return
	}
	if len(sess.chats) == maxSessionChats {
		sess.chats = sess.chats[:maxSessionChats-1]
	}
	sess.chats = slices.Insert(sess.chats, 0, id)
}
