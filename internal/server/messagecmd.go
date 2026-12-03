package server

import (
	"errors"

	"github.com/emmyfong/snow/pkg/api"
)

// errNoMessages is why a message command fails when agent messaging is off.
var errNoMessages = errors.New("server: agent messages are not set up")

// isMessageCommand reports whether cmd acts on the message log. The server
// runs those off its state goroutine, because delivery waits for a
// conversation.
func isMessageCommand(cmd *api.Command) bool {
	return cmd.Op == api.OpDeliverMessage || cmd.Op == api.OpResumeChain
}

// messageCommand delivers one message or resumes one chain for c's session.
// It runs on c's reader goroutine, never on the state goroutine.
func (s *Server) messageCommand(c *client, cmd *api.Command) {
	if err := cmd.Validate(); err != nil {
		s.refuse(c, api.CodeBadCommand, err)
		return
	}
	if s.messages == nil {
		s.refuse(c, api.CodeCommandFailed, errNoMessages)
		return
	}
	mine := false
	s.call(func(st *state) {
		if cmd.Op == api.OpDeliverMessage {
			mine = st.hasMessage(c.session, cmd.Args[api.ArgMessage])
		} else {
			mine = st.hasChain(c.session, cmd.Args[api.ArgChain])
		}
	})
	if !mine {
		s.refuse(c, api.CodeCommandFailed, errors.New("no such message exchange in this session"))
		return
	}
	var err error
	if cmd.Op == api.OpDeliverMessage {
		err = s.messages.Deliver(cmd.Args[api.ArgMessage])
	} else {
		err = s.messages.Resume(cmd.Args[api.ArgChain])
	}
	if err != nil {
		s.refuse(c, api.CodeCommandFailed, err)
	}
}

// hasMessage reports whether the session has the message id.
func (st *state) hasMessage(session, id string) bool {
	for _, m := range st.messages {
		if m.ID == id && m.Session == session {
			return true
		}
	}
	return false
}

// hasChain reports whether the session has the chain id.
func (st *state) hasChain(session, id string) bool {
	for _, c := range st.chains {
		if c.ID == id && c.Session == session {
			return true
		}
	}
	return false
}
