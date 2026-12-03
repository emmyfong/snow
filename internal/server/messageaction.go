package server

import (
	"errors"
	"fmt"

	"github.com/emmyfong/snow/pkg/api"
)

func (m *messageService) deliverMessage(id string) error {
	msg, ok := m.findMessage(id)
	if !ok {
		return fmt.Errorf("no message with ID %q", id)
	}
	if msg.State != api.MessageQueued {
		return fmt.Errorf("message %s is already %s", msg.ID, msg.State)
	}
	chain, ok := m.store.Chain(msg.Chain)
	if ok {
		switch {
		case chain.State == api.ChainPaused && chain.Reason == chainStoppedReason:
			return errors.New("the user stopped this exchange. Resume it to continue")
		case chain.State != api.ChainActive:
			if chain.Reason == chainLimitReason {
				chain.AutoTurns = 0
			}
			chain.State, chain.Reason, chain.UpdatedAt = api.ChainActive, "", m.now()
			if err := m.store.PutChain(chain); err != nil {
				return err
			}
		}
	}
	m.authorized[msg.ID] = true
	m.startDelivery(msg, false)
	m.changed()
	return nil
}

func (m *messageService) resumeChain(id string) error {
	chain, ok := m.store.Chain(id)
	if !ok {
		return fmt.Errorf("no message exchange with ID %q", id)
	}
	if chain.State == api.ChainActive {
		return errors.New("this exchange is already active")
	}
	chain.State, chain.AutoTurns, chain.Reason, chain.UpdatedAt = api.ChainActive, 0, "", m.now()
	if err := m.store.PutChain(chain); err != nil {
		return err
	}
	// The resumed exchange lifts the refusal for every agent in it, before
	// any delivery starts. A participant with nothing queued still sends or
	// receives the exchange's replies.
	allowed := map[string]bool{}
	allow := func(id string) error {
		if allowed[id] {
			return nil
		}
		allowed[id] = true
		if p, ok := m.peer(id); ok && p.Conv != nil {
			return p.Conv.AllowPeers()
		}
		return nil
	}
	for _, msg := range m.store.Messages() {
		if msg.Chain != chain.ID {
			continue
		}
		if err := allow(msg.Sender); err != nil {
			return err
		}
		if err := allow(msg.Recipient); err != nil {
			return err
		}
	}
	for _, msg := range m.store.Messages() {
		if msg.Chain == chain.ID && msg.State == api.MessageQueued {
			m.authorized[msg.ID] = true
			m.startDelivery(msg, false)
			break
		}
	}
	m.changed()
	return nil
}
