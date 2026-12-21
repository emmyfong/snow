package server

import (
	"maps"
	"slices"
	"time"

	"github.com/emmyfong/snow/pkg/api"
)

// agentKind is the kind of agent p runs, or "" when it runs none: a chat
// pane, or a terminal pane that runs an agent profile or whose program
// reports through snow hook, such as claude started by hand in a shell.
func (st *state) agentKind(p *pane) string {
	switch {
	case p.chat != nil:
		return api.AgentKindChat
	case p.agent != "" || st.srv.launch.isAgent(p.profile):
		return api.AgentKindClaudeCode
	}
	return ""
}

// agents lists every agent in the running sessions, by session name,
// window index, and pane ID. It stamps when each agent entered its state,
// so it runs after every change that can move one (see syncAgents).
func (st *state) agents() []api.AgentInfo {
	now := time.Now()
	out := []api.AgentInfo{}
	for _, name := range slices.Sorted(maps.Keys(st.sessions)) {
		sess := st.sessions[name]
		for _, w := range sess.windows {
			for _, id := range slices.Sorted(maps.Keys(w.panes)) {
				p := w.panes[id]
				kind := st.agentKind(p)
				if kind == "" {
					continue
				}
				state := p.agentNow()
				if state != p.agentWas || p.agentSince.IsZero() {
					p.agentWas, p.agentSince = state, now
				}
				out = append(out, agentInfo(sess, w, p, kind))
			}
		}
	}
	return out
}

// agentInfo describes the agent of kind in pane p of window w.
func agentInfo(sess *session, w *window, p *pane, kind string) api.AgentInfo {
	a := api.AgentInfo{
		Session: sess.name, Window: w.index, WindowName: w.name, Pane: p.id, Kind: kind,
		Profile: p.profile, Folder: p.folder(), State: p.agentWas, Since: p.agentSince,
		Worktree: p.worktree, Branch: p.branch,
	}
	if p.role != nil {
		a.Role, a.PermissionMode, a.ReadOnly = p.role.Title, p.role.PermissionMode, p.role.ReadOnly
	}
	if p.chat != nil {
		a.ID = p.chat.conv.ID()
		a.Messaging = conversationCapability(p.chat.conv)
		snap := &p.chat.snap
		a.Model, a.Cost = snap.Model, snap.Cost
		if a.State == api.AgentNeedsYou {
			a.Waits = api.AgentWaitsApproval
			if snap.Question != nil {
				a.Waits = api.AgentWaitsQuestion
			}
		}
	} else {
		// A terminal agent has no stable identity and no supported
		// delivery control.
		a.Messaging = api.MessageCapability{Reason: terminalMessageReason}
		a.Doing = p.doing
	}
	return a
}

// syncAgents sends the agent list to every client when it differs from
// the one they last heard. Call it after any change to sessions, windows,
// panes, or agent states.
func (st *state) syncAgents() {
	list := st.agents()
	msgs, chains := st.runningMessages()
	st.syncMessagePeers()
	if slices.EqualFunc(list, st.agentsSent, sameAgent) &&
		slices.Equal(msgs, st.messagesSent) && slices.Equal(chains, st.chainsSent) {
		return
	}
	before := st.agentsSent
	st.agentsSent, st.messagesSent, st.chainsSent = list, msgs, chains
	m := &api.AgentList{Agents: list, Messages: msgs, Chains: chains}
	for c := range st.clients {
		st.enqueue(c, m)
	}
	st.notifyChanges(before, list)
}

// runningMessages returns the retained messages and chains of the running
// sessions, oldest first.
func (st *state) runningMessages() ([]api.AgentMessage, []api.AgentChain) {
	var msgs []api.AgentMessage
	for _, m := range st.messages {
		if st.hasSession(m.Session) {
			m.Text = boardText(m.Text)
			msgs = append(msgs, m)
		}
	}
	if len(msgs) > api.MaxBoardMessages {
		msgs = msgs[len(msgs)-api.MaxBoardMessages:]
	}
	var chains []api.AgentChain
	for _, c := range st.chains {
		if st.hasSession(c.Session) {
			chains = append(chains, c)
		}
	}
	return msgs, chains
}

// setMessages takes the message service's log and shows it to the clients
// when it changed. Each log arrives in its own goroutine, so an older log
// can arrive after a newer one; seq tells them apart.
func (st *state) setMessages(seq uint64, msgs []api.AgentMessage, chains []api.AgentChain) {
	if seq < st.messagesSeq {
		return
	}
	st.messagesSeq = seq
	st.messages, st.chains = msgs, chains
	st.syncAgents()
}

// sameAgent reports whether a and b say the same.
func sameAgent(a, b api.AgentInfo) bool {
	sa, sb := a.Since, b.Since
	a.Since, b.Since = time.Time{}, time.Time{}
	return a == b && sa.Equal(sb)
}

// boardText cuts text to api.MaxBoardText characters, so a list of the
// newest messages stays inside one frame.
func boardText(text string) string {
	r := []rune(text)
	if len(r) <= api.MaxBoardText {
		return text
	}
	return string(r[:api.MaxBoardText]) + "..."
}

// hasSession reports whether name is a running session or a saved one. A
// saved session keeps its message log readable without starting an agent.
func (st *state) hasSession(name string) bool {
	if _, ok := st.sessions[name]; ok {
		return true
	}
	_, ok := st.saved[name]
	return ok
}
