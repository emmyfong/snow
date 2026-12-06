package server

import (
	"context"
	"time"

	"github.com/emmyfong/snow/pkg/api"
)

// signInCheck is one stored result of connectionStatus. Ready is not stored:
// a runtime start changes it, so each reply reads it live.
type signInCheck struct {
	status string    // a RuntimeStatus value
	reason string    // why the state is not known, when it is not
	at     time.Time // when the check ended
}

// signInMaxAge is how old a stored result may get before a list starts a new
// check.
const signInMaxAge = 5 * time.Minute

// signInNow reads the clock. Tests replace it.
var signInNow = time.Now

// signInCached reads the stored results and the ready flags of response's
// connections in one call. It returns the IDs that need a check: those with
// no stored result or one older than signInMaxAge. It never starts a check.
func (s *Server) signInCached(response *api.RuntimeConnections) []string {
	now := signInNow()
	var stale []string
	s.call(func(st *state) {
		for i := range response.Connections {
			id := response.Connections[i].ID
			response.Connections[i].Ready = st.runtimeReady[id]
			check, ok := st.runtimeSignIn[id]
			if !ok {
				stale = append(stale, id)
				continue
			}
			response.Connections[i].Status = check.status
			response.Connections[i].Reason = check.reason
			response.Connections[i].CheckedAt = check.at
			if now.Sub(check.at) >= signInMaxAge {
				stale = append(stale, id)
			}
		}
	})
	return stale
}

// refreshSignIn starts one background check for a connection, unless one runs
// or a sign-in change runs for it. It runs off the model goroutine, so its
// call cannot deadlock.
func (s *Server) refreshSignIn(facts runtimeFacts, id string) {
	var gen uint64
	started := false
	s.call(func(st *state) {
		if st.runtimeAuth[id] || st.runtimeChecking[id] {
			return
		}
		if st.runtimeChecking == nil {
			st.runtimeChecking = map[string]bool{}
		}
		st.runtimeChecking[id] = true
		gen = st.runtimeSignInGen[id]
		started = true
	})
	if !started {
		return
	}
	go func() {
		check := s.checkSignIn(facts, id)
		s.post(func(st *state) {
			if st.runtimeSignInGen[id] == gen {
				if st.runtimeSignIn == nil {
					st.runtimeSignIn = map[string]signInCheck{}
				}
				st.runtimeSignIn[id] = check
			}
			delete(st.runtimeChecking, id)
		})
	}()
}

// checkSignIn asks a connection's own Claude for its sign-in state. It never
// runs on the model goroutine.
func (s *Server) checkSignIn(facts runtimeFacts, id string) signInCheck {
	connection, err := s.runtimeConnection(facts, id)
	if err != nil {
		return signInCheck{status: api.RuntimeStatusUnknown, reason: err.Error(), at: signInNow()}
	}
	info, err := s.connectionStatus(context.Background(), facts, connection)
	if err != nil {
		s.log.Warn("check a connection's sign-in state", "err", err)
		return signInCheck{status: api.RuntimeStatusUnknown, reason: err.Error(), at: signInNow()}
	}
	return signInCheck{status: info.Status, reason: info.Reason, at: signInNow()}
}
