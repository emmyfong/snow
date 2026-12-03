package server

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/emmyfong/snow/internal/msgstore"
	"github.com/emmyfong/snow/internal/tool"
	"github.com/emmyfong/snow/pkg/api"
)

// Send records a message from from to to. It implements tool.MessageSender.
func (m *messageService) Send(ctx context.Context, from, to, task, text string) (tool.MessageReceipt, error) {
	res := make(chan sendResult, 1)
	select {
	case m.cmds <- sendCmd{from: from, to: to, task: task, text: text, res: res}:
	case <-ctx.Done():
		return tool.MessageReceipt{}, ctx.Err()
	case <-m.quit:
		return tool.MessageReceipt{}, errors.New("the server is shutting down")
	}
	select {
	case r := <-res:
		return tool.MessageReceipt{ID: r.id, State: r.state}, r.err
	case <-m.quit:
		return tool.MessageReceipt{}, errors.New("the server is shutting down")
	}
}

// Peers lists the agents from may message. It implements
// tool.MessageSender.
func (m *messageService) Peers(ctx context.Context, from string) ([]tool.Peer, error) {
	res := make(chan peersResult, 1)
	select {
	case m.cmds <- peersCmd{from: from, res: res}:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-m.quit:
		return nil, errors.New("the server is shutting down")
	}
	select {
	case r := <-res:
		return r.peers, r.err
	case <-m.quit:
		return nil, errors.New("the server is shutting down")
	}
}

// Deliver delivers one queued message under the user's explicit action.
func (m *messageService) Deliver(id string) error { return m.action(messageAction{id: id}) }

// Resume activates the paused chain of a message again, resets its turn
// count, and delivers its next queued message.
func (m *messageService) Resume(chain string) error {
	return m.action(messageAction{resume: true, id: chain})
}

func (m *messageService) action(a messageAction) error {
	a.res = make(chan error, 1)
	select {
	case m.cmds <- a:
	case <-m.quit:
		return errors.New("the server is shutting down")
	}
	select {
	case err := <-a.res:
		return err
	case <-m.quit:
		return errors.New("the server is shutting down")
	}
}

func (m *messageService) handle(cmd any) {
	switch cmd := cmd.(type) {
	case sendCmd:
		cmd.res <- m.send(cmd)
	case peersCmd:
		cmd.res <- m.peersFor(cmd.from)
	case messageAction:
		if cmd.resume {
			cmd.res <- m.resumeChain(cmd.id)
		} else {
			cmd.res <- m.deliverMessage(cmd.id)
		}
	}
}

func (m *messageService) send(c sendCmd) sendResult {
	from, ok := m.peer(c.from)
	if !ok {
		return sendResult{err: fmt.Errorf("%w: this conversation cannot message other agents", tool.ErrNoMessages)}
	}
	if utf8.RuneCountInString(c.text) > api.MaxMessageText {
		return sendResult{err: fmt.Errorf("%w: the message is over %d characters", tool.ErrBadMessage, api.MaxMessageText)}
	}
	if utf8.RuneCountInString(c.task) > api.MaxMessageTask {
		return sendResult{err: fmt.Errorf("%w: the task is over %d characters", tool.ErrBadMessage, api.MaxMessageTask)}
	}
	if c.from == c.to {
		return sendResult{err: errors.New("a message needs another agent. Use list_agents to find one")}
	}
	to, ok := m.peer(c.to)
	if !ok {
		return sendResult{err: fmt.Errorf("no agent with ID %q in %s. Use list_agents to find one", c.to, from.Session)}
	}
	if to.Session != from.Session {
		return sendResult{err: errors.New("agents send messages only inside their own session")}
	}
	if !to.Receives {
		return sendResult{err: fmt.Errorf("agent %q cannot receive a message: %s", to.Name, to.Reason)}
	}
	if n := m.queuedFor(c.to); n >= api.MaxQueuedMessages {
		return sendResult{err: fmt.Errorf("%q has %d messages that wait. Wait for it to read them", to.Name, n)}
	}
	chain, auto := m.chainFor(c.from, from.Session)
	now := m.now()
	msg := api.AgentMessage{
		ID: msgstore.MessageID(), Session: from.Session, Chain: chain.ID,
		Sender: c.from, SenderName: from.Name, Recipient: c.to, RecipientName: to.Name,
		Task: c.task, Text: c.text, State: api.MessageQueued, Auto: auto,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := m.store.Put(msg); err != nil {
		return sendResult{err: err}
	}
	m.changed()
	return sendResult{id: msg.ID, state: msg.State}
}

// chainFor returns the chain a message from agent belongs to: the chain of
// the turn agent runs now when it is active, else a new paused chain. The
// message is automatic only inside an active chain.
func (m *messageService) chainFor(agent, session string) (api.AgentChain, bool) {
	if chainID := m.turnChain(agent); chainID != "" {
		if chain, found := m.store.Chain(chainID); found && chain.State == api.ChainActive {
			return chain, true
		}
	}
	now := m.now()
	chain := api.AgentChain{
		ID: msgstore.ChainID(), Session: session, State: api.ChainPaused,
		Limit: api.MaxChainTurns, CreatedAt: now, UpdatedAt: now,
	}
	// A log this small cannot fail to save for a test store; a real store
	// error leaves the message without its chain, which the board can show.
	if err := m.store.PutChain(chain); err != nil {
		m.log.Warn("save message chain", "err", err)
	}
	return chain, false
}

// turnChain returns the chain of the turn agent runs now, or "". A delivered
// message starts that turn, so the chain is known from the delivery before
// the turn's started event reaches the loop.
func (m *messageService) turnChain(agent string) string {
	if ack, ok := m.turns[agent]; ok {
		return ack.chain
	}
	if id := m.delivering[agent]; id != "" {
		if msg, ok := m.findMessage(id); ok {
			return msg.Chain
		}
	}
	return ""
}

func (m *messageService) peer(id string) (messagePeer, bool) {
	if m.peers == nil {
		return messagePeer{}, false
	}
	p, ok := m.peers.byID[id]
	return p, ok
}

func (m *messageService) peersFor(from string) peersResult {
	sender, ok := m.peer(from)
	if !ok {
		return peersResult{err: errors.New("this conversation cannot message other agents")}
	}
	var out []tool.Peer
	for _, id := range m.peers.bySession[sender.Session] {
		if id == from {
			continue
		}
		p := m.peers.byID[id]
		out = append(out, tool.Peer{
			ID: p.ID, Name: p.Name, Kind: p.Kind, Folder: p.Folder,
			Receives: p.Receives, Reason: p.Reason,
		})
	}
	return peersResult{peers: out}
}

// queuedFor counts the messages that wait for recipient.
func (m *messageService) queuedFor(recipient string) int {
	n := 0
	for _, msg := range m.store.Messages() {
		if msg.Recipient == recipient && msg.State == api.MessageQueued {
			n++
		}
	}
	return n
}

func (m *messageService) findMessage(id string) (api.AgentMessage, bool) {
	for _, msg := range m.store.Messages() {
		if msg.ID == id {
			return msg, true
		}
	}
	return api.AgentMessage{}, false
}
