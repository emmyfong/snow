package server

import (
	"errors"
	"fmt"
	"time"

	"github.com/emmyfong/snow/internal/agent"
	"github.com/emmyfong/snow/pkg/api"
)

// pumpAll delivers the queued messages of every active chain that can go
// now. A paused chain never starts work.
func (m *messageService) pumpAll() {
	m.applyPending()
	for _, chain := range m.store.Chains() {
		if chain.State == api.ChainActive {
			m.pump(chain.ID)
		}
	}
}

// applyPending applies the turn and stop events already posted. The loop
// picks among ready channels at random, so a retry could otherwise start a
// delivery ahead of a stop the user sent first.
func (m *messageService) applyPending() {
	for {
		select {
		case e := <-m.events:
			m.handleTurn(e)
		default:
			return
		}
	}
}

// pump delivers what an active chain may deliver now. It stops at the
// chain's automatic turn limit and pauses the chain with the reason.
func (m *messageService) pump(chainID string) {
	for _, msg := range m.store.Messages() {
		if msg.Chain != chainID || msg.State != api.MessageQueued {
			continue
		}
		if m.authorized[msg.ID] {
			m.startDelivery(msg, false)
			continue
		}
		if !msg.Auto {
			continue
		}
		// The recipient already runs a delivery that is still counted. Its
		// message stays queued until the turn ends, so the limit must not
		// be checked again for it: that would pause the chain before the
		// turn's reply joins it.
		if m.delivering[msg.Recipient] != "" {
			continue
		}
		chain, ok := m.store.Chain(chainID)
		if !ok || chain.State != api.ChainActive {
			return
		}
		if !chain.CanAuto() {
			m.pause(chainID, chainLimitReason)
			return
		}
		m.startDelivery(msg, true)
	}
}

// startDelivery sends msg to its recipient when the recipient is idle. auto
// counts against the chain's automatic turns; a user delivery does not.
func (m *messageService) startDelivery(msg api.AgentMessage, auto bool) bool {
	if m.delivering[msg.Recipient] != "" {
		return false
	}
	peer, ok := m.peer(msg.Recipient)
	if !ok || peer.Conv == nil || !peer.Receives {
		reason := "the recipient is gone"
		if ok && peer.Reason != "" {
			reason = peer.Reason
		}
		if _, _, err := m.store.Update(msg.ID, api.MessageRejected, reason, m.now()); err != nil {
			m.log.Warn("save message state", "err", err)
		}
		delete(m.authorized, msg.ID)
		m.changed()
		return false
	}
	if auto {
		chain, ok := m.store.Chain(msg.Chain)
		if !ok || chain.State != api.ChainActive || !chain.CanAuto() {
			if ok && chain.State == api.ChainActive {
				m.pause(chain.ID, chainLimitReason)
			}
			return false
		}
		chain.AutoTurns++
		chain.UpdatedAt = m.now()
		if err := m.store.PutChain(chain); err != nil {
			m.log.Warn("save message chain", "err", err)
		}
	}
	m.delivering[msg.Recipient] = msg.ID
	m.wg.Add(1)
	go m.deliver(peer, msg, auto)
	return true
}

func (m *messageService) deliver(peer messagePeer, msg api.AgentMessage, auto bool) {
	defer m.wg.Done()
	result := deliveryResult{msg: msg, recipient: msg.Recipient, auto: auto}
	select {
	case <-m.quit:
		return
	default:
	}
	if !peer.Conv.Idle() {
		result.busy = true
	} else if err := peer.Conv.SendPeer(deliveryText(msg), msg.ID); errors.Is(err, agent.ErrPeerRefused) {
		result.refused = true
	} else {
		result.err = err
	}
	select {
	case m.results <- result:
	case <-m.quit:
	}
}

// finishDelivery records the outcome of one delivery. A delivered message
// keeps its recipient in delivering until the turn acknowledges it, so no
// second message starts before the first one is seen.
func (m *messageService) finishDelivery(r deliveryResult) {
	stopped := m.stopping[r.msg.ID]
	delete(m.stopping, r.msg.ID)
	if stopped && !r.refused && !r.busy && r.err == nil {
		// The run took the message before the stop reached it. Snow cannot
		// confirm that the turn saw it.
		delete(m.delivering, r.recipient)
		delete(m.authorized, r.msg.ID)
		if _, _, err := m.store.Update(r.msg.ID, api.MessageUnknown, messageUncertainNote, m.now()); err != nil {
			m.log.Warn("save message state", "err", err)
		}
		m.changed()
		return
	}
	if r.refused {
		// The message stays queued, with its reason, until the user resumes
		// the exchange or sends the run a message.
		delete(m.delivering, r.recipient)
		delete(m.authorized, r.msg.ID)
		if r.auto {
			m.rollbackTurn(r.msg.Chain)
		} else {
			// The user's delivery reached a stopped run. Pause the exchange it
			// opened, so it does not stay active with nothing to wake it.
			m.pause(r.msg.Chain, chainStoppedReason)
		}
		if _, _, err := m.store.Update(r.msg.ID, api.MessageQueued, agent.ErrPeerRefused.Error(), m.now()); err != nil {
			m.log.Warn("save message state", "err", err)
		}
		m.changed()
		return
	}
	if r.busy || r.err != nil {
		delete(m.delivering, r.recipient)
	}
	if r.busy {
		if r.auto {
			m.rollbackTurn(r.msg.Chain)
		}
		// A user delivery waits for the recipient to become idle; an
		// automatic one waits for the next turn to end.
		m.scheduleRetry()
		m.changed()
		return
	}
	if r.err != nil {
		if r.auto {
			m.rollbackTurn(r.msg.Chain)
		}
		delete(m.authorized, r.msg.ID)
		if _, _, err := m.store.Update(r.msg.ID, api.MessageRejected, r.err.Error(), m.now()); err != nil {
			m.log.Warn("save message state", "err", err)
		}
		m.changed()
		m.pumpAll()
		return
	}
	delete(m.authorized, r.msg.ID)
	if _, _, err := m.store.Update(r.msg.ID, api.MessageDelivered, "", m.now()); err != nil {
		m.log.Warn("save message state", "err", err)
	}
	m.changed()
	m.pumpAll()
}

// scheduleRetry asks the loop to pump again after busyRetry. One timer
// serves all busy recipients; a second call while it waits does nothing.
func (m *messageService) scheduleRetry() {
	if m.retry != nil {
		return
	}
	m.retry = time.AfterFunc(busyRetry, func() {
		select {
		case m.events <- turnEvent{kind: "retry"}:
		case <-m.quit:
		}
	})
}

// rollbackTurn takes back the turn startDelivery counted for a delivery
// that did not reach the recipient.
func (m *messageService) rollbackTurn(chainID string) {
	chain, ok := m.store.Chain(chainID)
	if !ok || chain.AutoTurns == 0 {
		return
	}
	chain.AutoTurns--
	chain.UpdatedAt = m.now()
	if err := m.store.PutChain(chain); err != nil {
		m.log.Warn("save message chain", "err", err)
	}
}

// deliveryText is what the recipient's turn starts with. It names the
// message ID, so Snow acknowledges the exact message.
func deliveryText(msg api.AgentMessage) string {
	name := msg.SenderName
	if name == "" {
		name = msg.Sender
	}
	header := fmt.Sprintf("Message from agent %q (%s):", name, msg.ID)
	if msg.Task != "" {
		header += "\nTask: " + msg.Task
	}
	return header + "\n\n" + msg.Text
}
