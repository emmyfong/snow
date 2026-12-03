package api

import "time"

// Agent message states, in AgentMessage.State. A message starts queued. It
// becomes delivered when the recipient's transport accepts it, and
// acknowledged when the recipient starts a turn for it. Rejected means no
// delivery was attempted, for example because the recipient cannot receive
// or the user stopped it. Unknown means the transport may have accepted the
// message but Snow cannot confirm it; Snow never retries it as a new task.
const (
	MessageQueued       = "queued"
	MessageDelivered    = "delivered"
	MessageAcknowledged = "acknowledged"
	MessageRejected     = "rejected"
	MessageUnknown      = "unknown"
)

// Message chain states, in AgentChain.State. A new chain waits paused until
// the user delivers its first message. It becomes active then, and paused
// again at its limit, after a stop, or after a restart.
const (
	ChainPaused = "paused"
	ChainActive = "active"
	ChainEnded  = "ended"
)

// Message transports, in MessageCapability.Transport. A direct-API chat
// takes a message through Snow's own conversation queue. A Snow-owned
// Claude Code chat takes one through the runtime's prompt control.
const (
	MessageTransportChatQueue    = "snow-chat-queue"
	MessageTransportClaudePrompt = "claude-runtime-prompt"
)

// Agent message limits. They bound one message, one recipient's queue, the
// records the board keeps, and the automatic turns one chain may start.
const (
	MaxMessageText      = 4096
	MaxMessageTask      = 200
	MaxQueuedMessages   = 20
	MaxRetainedMessages = 200
	MaxRetainedChains   = 50
	MaxChainTurns       = 8
	// MaxBoardMessages is how many of the newest messages an agent list
	// carries. The board shows fewer; the rest stay in the saved log.
	// ChainReasonLimit is the reason a chain pauses at its automatic turn limit.
	ChainReasonLimit = "automatic turn limit reached"
	MaxBoardMessages = 50
	// MaxBoardText is how many characters of a message's text an agent list
	// carries. The board shows one line of it.
	MaxBoardText = 500
)

// AgentMessage is one attributable message between agents. Sender and
// Recipient are stable agent IDs: a chat's conversation ID. Chain groups
// the messages of one user-started exchange. Auto is true when the message
// started a turn without the user's Deliver action. Reason says why Snow
// rejected, paused, or could not confirm delivery.
type AgentMessage struct {
	ID            string    `json:"id"`
	Session       string    `json:"session"`
	Chain         string    `json:"chain,omitempty"`
	Sender        string    `json:"sender"`
	SenderName    string    `json:"senderName,omitempty"`
	Recipient     string    `json:"recipient"`
	RecipientName string    `json:"recipientName,omitempty"`
	Task          string    `json:"task,omitempty"`
	Text          string    `json:"text"`
	State         string    `json:"state"`
	Reason        string    `json:"reason,omitempty"`
	Auto          bool      `json:"auto,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// AgentChain is one user-started message exchange. AutoTurns counts the
// automatic turns every participating agent started, and Limit is the most
// it may start before it pauses. A limit of 0 means MaxChainTurns.
type AgentChain struct {
	ID        string    `json:"id"`
	Session   string    `json:"session"`
	State     string    `json:"state"`
	AutoTurns int       `json:"autoTurns"`
	Limit     int       `json:"limit"`
	Reason    string    `json:"reason,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// MessageCapability says whether one agent can receive a message. Transport
// and Version name the supported control; Reason says why an agent cannot
// receive. A terminal agent has no supported delivery control, so Snow
// rejects messages to it rather than typing into its terminal.
type MessageCapability struct {
	Receives  bool   `json:"receives"`
	Transport string `json:"transport,omitempty"`
	Runtime   string `json:"runtime,omitempty"`
	Version   string `json:"version,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

// Rejected reports whether a message reached a state that Snow will not change
// without a new user action.
func (m AgentMessage) Rejected() bool {
	return m.State == MessageRejected
}

// CanAuto reports whether chain c may start another automatic turn.
func (c AgentChain) CanAuto() bool {
	limit := c.Limit
	if limit <= 0 {
		limit = MaxChainTurns
	}
	return c.State == ChainActive && c.AutoTurns < limit
}

// LimitOr returns the chain's limit, or MaxChainTurns when it names none.
func (c AgentChain) LimitOr() int {
	if c.Limit <= 0 {
		return MaxChainTurns
	}
	return c.Limit
}
