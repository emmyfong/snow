package server

import (
	"log/slog"
	"sync"
	"time"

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
	chainLimitReason     = api.ChainReasonLimit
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
			// A stop posted before this command must apply first. Select
			// picks at random between ready channels, so a resume could
			// otherwise run before the stop and pause the chain again.
			m.drainTurns()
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

// drainTurns applies the turn events already queued, without waiting for
// more.
func (m *messageService) drainTurns() {
	for {
		select {
		case e := <-m.events:
			m.handleTurn(e)
		default:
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
		// The loop is behind. This goroutine must not block, and a stop
		// must not be lost, so the event waits for room in its own goroutine.
		go func() {
			select {
			case m.events <- e:
			case <-m.quit:
			}
		}()
	}
}

// changed publishes the log and tells the server's state goroutine.
func (m *messageService) changed() {
	m.messages, m.chains = m.store.Messages(), m.store.Chains()
	if m.post != nil {
		m.post(m.messages, m.chains)
	}
}
