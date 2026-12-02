package server

import (
	"maps"
	"path"
	"slices"
	"strconv"

	"github.com/emmyfong/snow/internal/clauderuntime"
	"github.com/emmyfong/snow/pkg/api"
)

// terminalMessageReason says why Snow cannot deliver a message to a
// terminal agent. Snow never types into an agent's terminal.
const terminalMessageReason = "Snow cannot deliver a message to a terminal agent"

// conversationCapability is how Snow delivers a message to conv.
func conversationCapability(conv conversation) api.MessageCapability {
	if _, ok := conv.(*claudeConversation); ok {
		return api.MessageCapability{
			Receives: true, Transport: api.MessageTransportClaudePrompt,
			Runtime: "claude-code", Version: clauderuntime.ReferenceVersion,
		}
	}
	return api.MessageCapability{
		Receives: true, Transport: api.MessageTransportChatQueue,
		Runtime: "snow-agent", Version: strconv.Itoa(api.ProtocolVersion),
	}
}

// messagePeers lists every chat that can take part in messages, by agent
// ID and by session. A terminal agent has no stable identity, so it is not
// a peer.
func (st *state) messagePeers() *peerSet {
	set := &peerSet{byID: map[string]messagePeer{}, bySession: map[string][]string{}}
	for _, name := range slices.Sorted(maps.Keys(st.sessions)) {
		sess := st.sessions[name]
		for _, w := range sess.windows {
			for _, id := range slices.Sorted(maps.Keys(w.panes)) {
				p := w.panes[id]
				if p.chat == nil {
					continue
				}
				conv := p.chat.conv
				agent := conv.ID()
				capab := conversationCapability(conv)
				peer := messagePeer{
					ID: agent, Name: chatName(p), Session: sess.name, Kind: api.AgentKindChat,
					Folder: p.folder(), Transport: capab.Transport, Version: capab.Version,
					Receives: capab.Receives, Reason: capab.Reason, Conv: conv,
				}
				set.byID[agent] = peer
				set.bySession[sess.name] = append(set.bySession[sess.name], agent)
			}
		}
	}
	return set
}

// chatName is what a message names p's agent by: the chat's title, else
// its folder.
func chatName(p *pane) string {
	if title := p.chat.snap.Title; title != "" {
		return title
	}
	if base := path.Base(p.folder()); base != "." && base != "/" && base != "" {
		return "Chat in " + base
	}
	return "Chat"
}

// syncMessagePeers offers the current peers to the message service without
// blocking the state goroutine.
func (st *state) syncMessagePeers() {
	if st.srv.messages != nil {
		st.srv.messages.sync(st.messagePeers())
	}
}
