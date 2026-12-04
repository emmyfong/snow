package server

import (
	"strings"

	"github.com/emmyfong/snow/pkg/api"
)

func (m *messageService) handleTurn(e turnEvent) {
	switch e.kind {
	case "started":
		m.ackTurn(e)
	case "ended":
		if ack, ok := m.turns[e.agent]; ok && ack.turn == e.turn {
			delete(m.turns, e.agent)
		}
		m.pumpAll()
	case "stop":
		m.stopAgent(e.agent)
	case "pump":
		m.pumpAll()
	case "retry":
		m.retry = nil
		m.pumpAll()
	}
}

func (m *messageService) ackTurn(e turnEvent) {
	id := m.delivering[e.agent]
	if id == "" {
		return
	}
	if e.peer != id && !strings.Contains(e.text, "("+id+")") {
		return
	}
	msg, ok := m.findMessage(id)
	if !ok {
		return
	}
	if _, _, err := m.store.Update(id, api.MessageAcknowledged, "", m.now()); err != nil {
		m.log.Warn("save message state", "err", err)
	}
	delete(m.delivering, e.agent)
	delete(m.authorized, id)
	m.turns[e.agent] = turnAck{msg: msg.ID, chain: msg.Chain, turn: e.turn, auto: msg.Auto}
	m.changed()
}

// stopAgent pauses every exchange the stopped run took part in, and takes
// back a peer message that still waits in its queue. An exchange counts
// even when no message is in flight: a queued message for the run must not
// wake it after the user stopped it.
func (m *messageService) stopAgent(agent string) {
	chains := map[string]bool{}
	if ack, ok := m.turns[agent]; ok {
		chains[ack.chain] = true
	}
	id := m.delivering[agent]
	if id != "" {
		if msg, ok := m.findMessage(id); ok {
			chains[msg.Chain] = true
		}
	}
	for _, msg := range m.store.Messages() {
		if msg.Sender == agent || msg.Recipient == agent {
			chains[msg.Chain] = true
		}
	}
	for chain := range chains {
		if chain != "" {
			m.pause(chain, chainStoppedReason)
		}
	}
	if id == "" {
		return
	}
	peer, ok := m.peer(agent)
	if !ok || peer.Conv == nil {
		return
	}
	dropped, err := peer.Conv.DropPeer(id)
	if err != nil {
		m.log.Warn("drop peer message", "err", err)
	}
	msg, _ := m.findMessage(id)
	if !dropped {
		if msg.State == api.MessageDelivered {
			// The run took the message and cannot give it back. Its result
			// is already in, so no later attempt result will settle it.
			delete(m.delivering, agent)
			if _, _, err := m.store.Update(id, api.MessageUnknown, messageUncertainNote, m.now()); err != nil {
				m.log.Warn("save message state", "err", err)
			}
			m.changed()
			return
		}
		// The attempt has not reached the run yet. Its result tells which.
		m.stopping[id] = true
		return
	}
	delete(m.delivering, agent)
	if msg.Auto {
		m.rollbackTurn(msg.Chain)
	}
	if _, _, err := m.store.Update(id, api.MessageRejected, messageStoppedNote, m.now()); err != nil {
		m.log.Warn("save message state", "err", err)
	}
	m.changed()
}

func (m *messageService) pause(chainID, reason string) {
	chain, ok := m.store.Chain(chainID)
	if !ok || chain.State != api.ChainActive {
		return
	}
	chain.State, chain.Reason, chain.UpdatedAt = api.ChainPaused, reason, m.now()
	if err := m.store.PutChain(chain); err != nil {
		m.log.Warn("save message chain", "err", err)
	}
	m.changed()
}
