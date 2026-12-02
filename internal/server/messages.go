package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/emmyfong/snow/internal/agent"
	"github.com/emmyfong/snow/internal/msgstore"
	"github.com/emmyfong/snow/internal/tool"
	"github.com/emmyfong/snow/pkg/api"
)

// busyRetry is how long a delivery waits before it asks again. A recipient
// goes idle when its turn ends, and the service has no other signal for it.
const busyRetry = 100 * time.Millisecond

// Why Snow pauses a chain. The board shows the reason.
const (
	chainStoppedReason   = "stopped by the user"
	chainLimitReason     = "automatic turn limit reached"
	chainRestartReason   = "Snow restarted"
	messageStoppedNote   = "the user stopped the exchange before the message started"
	messageUncertainNote = "the user stopped the exchange before the recipient acknowledged the message"
)

// messagePeer is one agent the message service can deliver to. The state
// goroutine builds peers; the conversation is safe from any goroutine.
type messagePeer struct {
	ID, Name, Session, Kind, Folder string
	Transport, Version              string
	Receives                        bool
	Reason                          string
	Conv                            conversation
}

// peerSet is the peer list of every session, by agent ID.
type peerSet struct {
	byID      map[string]messagePeer
	bySession map[string][]string
}

// messageService owns the durable message log, the chain state, and the
// delivery bookkeeping. One goroutine owns it. It is not the server's
// state goroutine, so it may read and write the store there.
type messageService struct {
	store *msgstore.Store
	now   func() time.Time
	log   *slog.Logger
	post  func(msgs []api.AgentMessage, chains []api.AgentChain)

	cmds    chan any
	syncs   chan *peerSet
	events  chan turnEvent
	results chan deliveryResult
	quit    chan struct{}
	done    chan struct{}

	closeOnce sync.Once

	// wg counts deliveries that call into a conversation. Close waits for
	// them, so no delivery outlives the server.
	wg sync.WaitGroup

	// Owned by the service goroutine.
	peers      *peerSet
	messages   []api.AgentMessage
	chains     []api.AgentChain
	delivering map[string]string  // recipient ID → message ID the transport took
	turns      map[string]turnAck // recipient ID → the acknowledged turn it runs
	authorized map[string]bool    // message IDs the user delivered while the recipient was busy
	stopping   map[string]bool    // message IDs a stop found in flight; the attempt's result decides
	retry      *time.Timer        // asks for another delivery attempt when a recipient was busy
}

// turnAck records the message a recipient acknowledged and the turn it
// started.
type turnAck struct {
	msg   string
	chain string
	turn  int
	auto  bool
}

// turnEvent reports a chat turn to the service without blocking the state
// goroutine.
type turnEvent struct {
	kind  string // "started", "ended", "stop", "pump", "retry"
	agent string
	turn  int
	peer  string // for "started": the peer message ID, when the agent reports it
	text  string // for "started": the turn's text, for a runtime's ack
}

// deliveryResult is what a delivery goroutine reports.
type deliveryResult struct {
	msg       api.AgentMessage
	recipient string
	auto      bool
	busy      bool
	refused   bool // the run was stopped; the message waits for the user
	err       error
}

// sendCmd asks the service to record one message.
type sendCmd struct {
	from, to, task, text string
	res                  chan sendResult
}

type sendResult struct {
	id, state string
	err       error
}

// peersCmd asks the service for the peers one agent may reach.
type peersCmd struct {
	from string
	res  chan peersResult
}

type peersResult struct {
	peers []tool.Peer
	err   error
}

// messageAction asks the service to deliver a message or resume a chain.
type messageAction struct {
	id     string
	resume bool // resume the chain instead of delivering one message
	res    chan error
}

// newMessageService loads the log and starts no goroutine. Call start once
// the server's model goroutine runs.
func newMessageService(store *msgstore.Store, now func() time.Time, log *slog.Logger) *messageService {
	m := &messageService{
		store: store, now: now, log: log,
		cmds: make(chan any), syncs: make(chan *peerSet, 1),
		events: make(chan turnEvent, 256), results: make(chan deliveryResult, 64),
		quit: make(chan struct{}), done: make(chan struct{}),
		delivering: map[string]string{}, turns: map[string]turnAck{}, authorized: map[string]bool{},
		stopping: map[string]bool{},
	}
	if err := store.PauseActive(chainRestartReason, now()); err != nil {
		log.Warn("pause message chains", "err", err)
	}
	m.messages, m.chains = store.Messages(), store.Chains()
	return m
}

// start starts the service goroutine. post sends a changed log to the
// server's state goroutine without waiting for it.
func (m *messageService) start(post func([]api.AgentMessage, []api.AgentChain)) {
	m.post = post
	go m.loop()
}

// close stops the service and waits for its deliveries. Server.Close can
// run twice, so a second call only waits.
func (m *messageService) close() {
	m.closeOnce.Do(func() {
		close(m.quit)
		<-m.done
		if m.retry != nil {
			m.retry.Stop()
		}
	})
	m.wg.Wait()
}

// current returns the log as loaded when the service was built.
func (m *messageService) current() ([]api.AgentMessage, []api.AgentChain) {
	return m.messages, m.chains
}

func (m *messageService) loop() {
	defer close(m.done)
	for {
		select {
		case cmd := <-m.cmds:
			m.handle(cmd)
		case set := <-m.syncs:
			m.peers = set
			m.pumpAll()
		case e := <-m.events:
			m.handleTurn(e)
		case r := <-m.results:
			m.finishDelivery(r)
		case <-m.quit:
			return
		}
	}
}

// sync offers set without blocking. A newer set replaces one that waits.
func (m *messageService) sync(set *peerSet) {
	select {
	case <-m.quit:
		return
	default:
	}
	select {
	case m.syncs <- set:
		return
	default:
	}
	select {
	case <-m.syncs:
	default:
	}
	select {
	case m.syncs <- set:
	case <-m.quit:
	}
}

// turnStarted reports a turn that started. It never blocks the state
// goroutine; a lost event leaves a message delivered, not acknowledged.
func (m *messageService) turnStarted(agent string, turn int, peer, text string) {
	m.event(turnEvent{kind: "started", agent: agent, turn: turn, peer: peer, text: text})
}

// turnEnded reports a turn that ended.
func (m *messageService) turnEnded(agent string, turn int) {
	m.event(turnEvent{kind: "ended", agent: agent, turn: turn})
}

// stop pauses the chain of a run the user stopped, so no queued message
// starts work in it.
func (m *messageService) stop(agent string) {
	m.event(turnEvent{kind: "stop", agent: agent})
}

func (m *messageService) event(e turnEvent) {
	select {
	case m.events <- e:
	case <-m.quit:
	default:
		m.log.Warn("drop message event", "kind", e.kind, "agent", e.agent)
	}
}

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
		return sendResult{err: errors.New("this conversation cannot message other agents")}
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
	// The resumed exchange lifts the refusal for every recipient it still
	// has to reach, before any delivery starts.
	allowed := map[string]bool{}
	for _, msg := range m.store.Messages() {
		if msg.Chain != chain.ID || msg.State != api.MessageQueued || allowed[msg.Recipient] {
			continue
		}
		allowed[msg.Recipient] = true
		if p, ok := m.peer(msg.Recipient); ok && p.Conv != nil {
			if err := p.Conv.AllowPeers(); err != nil {
				return err
			}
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

func (m *messageService) findMessage(id string) (api.AgentMessage, bool) {
	for _, msg := range m.store.Messages() {
		if msg.ID == id {
			return msg, true
		}
	}
	return api.AgentMessage{}, false
}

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
	if !dropped {
		// The attempt has not reached the run yet, or the run took the
		// message already. The attempt's result tells which.
		m.stopping[id] = true
		return
	}
	delete(m.delivering, agent)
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

// changed publishes the log and tells the server's state goroutine.
func (m *messageService) changed() {
	m.messages, m.chains = m.store.Messages(), m.store.Chains()
	if m.post != nil {
		m.post(m.messages, m.chains)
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
