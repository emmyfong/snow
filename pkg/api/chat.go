package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// Pane kinds, in PaneInfo.Kind.
const (
	PaneTerminal = "terminal" // a program in a pseudo-terminal; PaneUpdate carries its screen
	PaneChat     = "chat"     // a conversation with an agent; ChatSnapshot and ChatEvent carry it
)

// ChatSnapshot is the whole state of one chat pane. The server sends it
// when a client attaches, when a chat pane opens, and again to a client
// that fell behind; the client replaces what it had for the pane. Later
// ChatEvents change it through Apply.
type ChatSnapshot struct {
	Pane         int    `json:"pane"`
	Agent        string `json:"agent"`        // the agent the pane shows
	Conversation string `json:"conversation"` // the conversation's ID
	Title        string `json:"title,omitempty"`
	// Folder is the conversation's folder. Relative paths in the transcript
	// and the file picker are below it.
	Folder  string `json:"folder,omitempty"`
	Model   string `json:"model"` // "provider/model" the next turn uses
	Effort  string `json:"effort,omitempty"`
	Mode    string `json:"mode"`  // the approval mode, for example "ask"
	State   string `json:"state"` // one of the ChatState* values
	Running bool   `json:"running,omitempty"`
	Turn    int    `json:"turn,omitempty"` // the running or last turn
	// Earlier counts the oldest entries left out to keep the snapshot
	// inside MaxFrameSize.
	Earlier int         `json:"earlier,omitempty"`
	Entries []ChatEntry `json:"entries"`
	// Pending is the approval request the turn waits for, or nil.
	Pending *ChatApproval `json:"pending,omitempty"`
	// Question is the open question, or nil. A running turn may wait for
	// it; after an interrupt or a restart, an answer starts a new turn.
	Question *ChatQuestion `json:"question,omitempty"`
	// Tasks is the agent's task list, in order; absent means none.
	Tasks       []ChatTask `json:"tasks,omitempty"`
	Queue       []string   `json:"queue"` // messages that wait for the running turn to end
	QueuePaused bool       `json:"queuePaused,omitempty"`
	Usage       *ChatUsage `json:"usage,omitempty"` // of the last reply
	// Cost is the estimated cost of the conversation's priced replies, in
	// US dollars.
	Cost float64 `json:"cost,omitempty"`
	// Runtime is absent for Snow's direct-API loop.
	Runtime *RuntimeInfo `json:"runtime,omitempty"`
	// Compacting marks an explicit runtime compaction, apart from user turns.
	Compacting bool `json:"compacting,omitempty"`
}

// Chat states, in ChatSnapshot.State and ChatEvent.State.
const (
	ChatStateIdle       = "idle"
	ChatStateStreaming  = "streaming" // waiting for the model
	ChatStateTool       = "tool"      // running a tool
	ChatStateApproval   = "approval"  // waiting for the user's answer
	ChatStateStarting   = "starting"
	ChatStateCompacting = "compacting"
	ChatStateStopping   = "stopping"
	ChatStateStopped    = "stopped"
)

// ChatEntry is one item of a chat transcript.
type ChatEntry struct {
	Kind string `json:"kind"` // one of the Entry* values
	Turn int    `json:"turn,omitempty"`
	// Text is the message for ChatEntryUser, the reply so far for
	// ChatEntryAssistant and ChatEntryThinking, the new model for ChatEntryModel, and
	// the model ID the vendor reported for ChatEntryReported.
	Text string `json:"text,omitempty"`
	// Requested is the "provider/model" a turn asked for, for
	// ChatEntryReported.
	Requested string `json:"requested,omitempty"`
	// Cut marks an ChatEntryAssistant reply that stopped before the model
	// finished it.
	Cut   bool       `json:"cut,omitempty"`
	Tool  *ChatTool  `json:"tool,omitempty"`  // for ChatEntryTool
	Error *ChatError `json:"error,omitempty"` // for ChatEntryError
	// Compaction describes a runtime compaction or its outcome.
	Compaction *ChatCompaction `json:"compaction,omitempty"`
}

// Kinds of ChatEntry.
const (
	ChatEntryUser        = "user"        // a message the user sent
	ChatEntryAssistant   = "assistant"   // the model's reply text
	ChatEntryThinking    = "thinking"    // the model's visible reasoning
	ChatEntryTool        = "tool"        // a tool call and, once it ran, its result
	ChatEntryModel       = "model"       // the model changed from the next turn on
	ChatEntryInterrupted = "interrupted" // the user stopped the turn
	ChatEntryError       = "error"       // a turn, or a change, failed
	ChatEntryAnswer      = "answer"      // an answer saved in Snow, including one not yet delivered
	// ChatEntryReported says the vendor reported another model than the one
	// the turn asked for.
	ChatEntryReported   = "reported"
	ChatEntryCompaction = "compaction"
)

// ChatTool is one tool call and what came of it.
type ChatTool struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input,omitempty"`
	Diff  *ChatDiff       `json:"diff,omitempty"` // the change it asked to make
	// Done is set once the result arrived. Result is the result the model
	// got, cut to MaxToolResult bytes.
	Done    bool   `json:"done,omitempty"`
	Result  string `json:"result,omitempty"`
	IsError bool   `json:"isError,omitempty"`
}

// Bounds on what a client sends, so the messages and the queue a
// snapshot carries always fit a frame, even in JSON's longest escapes.
const (
	// MaxChatMessage bounds the bytes of a ChatInput's Text.
	MaxChatMessage = 16 << 10
	// MaxChatQueue bounds the messages that wait for a running turn; the
	// server refuses a message past it.
	MaxChatQueue = 4
)

// MaxToolResult bounds ChatTool.Result: a client shows a capped result, and
// a snapshot must fit in a frame.
const MaxToolResult = 16 << 10

// ChatApproval asks the user whether a tool call may run.
type ChatApproval struct {
	ID    string          `json:"id"` // the tool call's ID
	Tool  string          `json:"tool"`
	Input json.RawMessage `json:"input,omitempty"`
	Diff  *ChatDiff       `json:"diff,omitempty"`
	// Outside lists the paths outside the conversation folder that the
	// call names; they are why it asks, whatever the mode.
	Outside []string `json:"outside,omitempty"`
}

// ChatDiff is the change a tool call makes to one file.
type ChatDiff struct {
	Path string `json:"path"`
	Old  string `json:"old,omitempty"` // empty for a new file
	New  string `json:"new"`
}

// ChatUsage counts the tokens of one reply.
type ChatUsage struct {
	Requested  string  `json:"requested"`          // "provider/model" the turn asked for
	Reported   string  `json:"reported,omitempty"` // the model ID the vendor says it used
	Input      int     `json:"input"`
	Output     int     `json:"output"`
	CacheRead  int     `json:"cacheRead,omitempty"`
	CacheWrite int     `json:"cacheWrite,omitempty"`
	Cost       float64 `json:"cost,omitempty"` // in US dollars, estimated; valid when Priced
	Priced     bool    `json:"priced,omitempty"`
	// Cumulative means Cost is the runtime's session estimate, including prior
	// turns and restored spend. Replace the total instead of adding it twice.
	Cumulative bool `json:"cumulative,omitempty"`
	// Scope describes the token counters when they exclude child agents.
	Scope string `json:"scope,omitempty"`
	// Window is the model's context window in tokens; 0 means unknown.
	Window int `json:"window,omitempty"`
}

// ChatError says why a turn or a change failed, and what the user can do.
type ChatError struct {
	Code    string `json:"code"` // one of the ChatErr* values
	Message string `json:"message"`
	// RetryAfter is how many seconds to wait before a retry, when the
	// provider says; 0 means it did not.
	RetryAfter float64  `json:"retryAfter,omitempty"`
	Choices    []string `json:"choices,omitempty"` // ChatChoice* values
}

// Chat error codes. They mirror the typed provider errors; a client shows
// an unknown code as ChatErrOther.
const (
	ChatErrSave              = "save" // the conversation file could not be written
	ChatErrNoKey             = "no-key"
	ChatErrBadKey            = "bad-key"
	ChatErrModelNotFound     = "model-not-found"
	ChatErrRateLimited       = "rate-limited"
	ChatErrOverloaded        = "overloaded"
	ChatErrContextTooLong    = "context-too-long"
	ChatErrNetwork           = "network"
	ChatErrOther             = "other"
	ChatErrRuntimeConnection = "runtime-connection"
	ChatErrRuntimeProtocol   = "runtime-protocol"
	ChatErrRuntimeDelivery   = "runtime-delivery"
	ChatErrRuntimeStop       = "runtime-stop"
)

// Choices after a chat error. The server never takes one by itself.
const (
	ChatChoiceRetry     = "retry"      // send the turn again
	ChatChoicePickModel = "pick-model" // choose another model
	ChatChoiceWait      = "wait"       // wait for RetryAfter, then retry
	ChatChoiceLogin     = "login"      // save a key
)

// ChatEvent is one change to a chat pane, sent as the agent reports it.
// Kind says which fields are set. A receiver ignores a kind it does not
// know, so new kinds need no new ProtocolVersion.
type ChatEvent struct {
	Pane  int    `json:"pane"`
	Agent string `json:"agent"`
	Kind  string `json:"kind"` // one of the Event* values
	Turn  int    `json:"turn,omitempty"`
	// Text is the user's message for ChatEventTurnStarted (empty for a retry),
	// the new text for ChatEventText and ChatEventThinking, and the new title for
	// ChatEventTitle.
	Text     string        `json:"text,omitempty"`
	Reason   string        `json:"reason,omitempty"`   // for ChatEventTurnEnded: one of the End* values
	Tool     *ChatTool     `json:"tool,omitempty"`     // for ChatEventToolCall and ChatEventToolResult
	Approval *ChatApproval `json:"approval,omitempty"` // for ChatEventApproval
	// Question is the question for ChatEventQuestion, and holds only the
	// ID of the question answered for ChatEventAnswered.
	Question *ChatQuestion `json:"question,omitempty"`
	// Peer is the agent message that started the turn, for
	// ChatEventTurnStarted. Empty for the user's own turn.
	Peer   string     `json:"peer,omitempty"`
	Tasks  []ChatTask `json:"tasks,omitempty"`  // for ChatEventTasks: the whole list; absent means empty
	State  string     `json:"state,omitempty"`  // for ChatEventState
	Queue  []string   `json:"queue,omitempty"`  // for ChatEventQueue; absent means empty
	Paused bool       `json:"paused,omitempty"` // for ChatEventQueue
	Usage  *ChatUsage `json:"usage,omitempty"`  // for ChatEventUsage
	Model  string     `json:"model,omitempty"`  // for ChatEventModel
	Effort string     `json:"effort,omitempty"` // for ChatEventModel
	Mode   string     `json:"mode,omitempty"`   // for ChatEventMode
	// Error is why ChatEventTurnEnded failed, or why ChatEventModel or ChatEventMode
	// could not be saved; the model or mode then stays as it was.
	Error *ChatError `json:"error,omitempty"`
	// Runtime updates external session identity and owned task state.
	Runtime *RuntimeInfo `json:"runtime,omitempty"`
	// Compaction is the runtime compaction reported by ChatEventCompaction.
	Compaction *ChatCompaction `json:"compaction,omitempty"`
}

// Kinds of ChatEvent.
const (
	ChatEventTurnStarted = "turn-started"
	ChatEventTurnEnded   = "turn-ended"
	ChatEventText        = "text"
	ChatEventThinking    = "thinking"
	ChatEventToolCall    = "tool-call"
	ChatEventToolResult  = "tool-result"
	ChatEventApproval    = "approval"
	ChatEventQuestion    = "question" // the agent asks; the turn waits
	ChatEventAnswered    = "answered" // the question was answered; the turn goes on
	ChatEventTasks       = "tasks"    // the agent's task list changed
	ChatEventState       = "state"
	ChatEventQueue       = "queue"
	ChatEventUsage       = "usage"
	ChatEventModel       = "model"
	ChatEventMode        = "mode"
	ChatEventTitle       = "title"
	ChatEventRuntime     = "runtime"
	ChatEventError       = "error" // an operation failed while the run can remain active
	ChatEventCompaction  = "compaction"
)

// How a turn ends, in ChatEvent.Reason.
const (
	ChatEndDone        = "done"
	ChatEndInterrupted = "interrupted"
	ChatEndFailed      = "failed"
)

// ChatInput is what the user does in a chat pane.
type ChatInput struct {
	Pane  int    `json:"pane"`
	Agent string `json:"agent"`
	Kind  string `json:"kind"` // one of the Input* values
	// Text is the message for ChatInputMessage, the reason for a "no"
	// ChatInputAnswer, and the typed answer for ChatInputReply.
	Text     string `json:"text,omitempty"`
	ID       string `json:"id,omitempty"`       // for ChatInputAnswer and ChatInputReply: the request's or question's ID
	Decision string `json:"decision,omitempty"` // for ChatInputAnswer: one of the Decision* values
	// Model is the "provider/model" for ChatInputModel. Effort is the
	// reasoning effort; empty lets the provider choose.
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
	// SaveDefault also saves the model and effort as the default for new
	// chats.
	SaveDefault bool `json:"saveDefault,omitempty"`
	// Conversation is the ID of the conversation ChatInputResume opens.
	Conversation string `json:"conversation,omitempty"`
	// Mode is the approval mode for ChatInputMode: ChatModeAsk or
	// ChatModeAuto.
	Mode string `json:"mode,omitempty"`
	// Picked holds the labels picked for ChatInputReply. A reply picks
	// labels or types Text, not both.
	Picked []string `json:"picked,omitempty"`
	// Run identifies the current run of a runtime task for ChatInputStopTask.
	Run string `json:"run,omitempty"`
}

// Approval modes a chat takes.
const (
	ChatModeAsk  = "ask"  // ask before each tool that changes things
	ChatModeAuto = "auto" // run changes inside the folder without asking
)

// MaxChatTitle bounds a conversation's title, in characters.
const MaxChatTitle = 120

// Kinds of ChatInput.
const (
	ChatInputMessage     = "message"      // send Text; during a turn it waits in the queue
	ChatInputAnswer      = "answer"       // answer approval request ID
	ChatInputReply       = "reply"        // answer question ID with Picked or Text
	ChatInputInterrupt   = "interrupt"    // stop the running turn
	ChatInputRetry       = "retry"        // run the last turn again after a failure
	ChatInputModel       = "model"        // make the next turn use Model with Effort
	ChatInputNew         = "new"          // start a new conversation in this pane
	ChatInputResume      = "resume"       // open the past conversation Conversation in this pane
	ChatInputRename      = "rename"       // give the conversation the title Text
	ChatInputMode        = "mode"         // set the approval mode to Mode
	ChatInputEffort      = "effort"       // make the next turn use Effort; empty lets the provider choose
	ChatInputStopTask    = "stop-task"    // stop the owned runtime task ID and its descendants
	ChatInputSendNow     = "send-now"     // explicitly stop owned work, then send Text
	ChatInputResumeQueue = "resume-queue" // explicitly release paused messages
	ChatInputCompact     = "compact"      // compact through the current runtime
)

// Answers to an approval request.
const (
	ChatDecisionYes    = "yes"
	ChatDecisionAlways = "always" // yes to this tool for the rest of the conversation
	ChatDecisionNo     = "no"
)

// ErrInvalidChatInput is returned by ChatInput.Validate.
var ErrInvalidChatInput = errors.New("api: invalid chat input")

// Validate checks that in names a pane and an agent, and that its kind is
// known and has what that kind needs. Servers call it before acting on a
// ChatInput.
func (in *ChatInput) Validate() error {
	switch {
	case in.Pane <= 0:
		return fmt.Errorf("%w: no pane", ErrInvalidChatInput)
	case in.Agent == "":
		return fmt.Errorf("%w: no agent", ErrInvalidChatInput)
	}
	if len(in.Text) > MaxChatMessage {
		return fmt.Errorf("%w: text is over %d bytes", ErrInvalidChatInput, MaxChatMessage)
	}
	switch in.Kind {
	case ChatInputMessage, ChatInputSendNow:
		if in.Text == "" {
			return fmt.Errorf("%w: empty message", ErrInvalidChatInput)
		}
	case ChatInputAnswer:
		if in.ID == "" {
			return fmt.Errorf("%w: answer names no request", ErrInvalidChatInput)
		}
		switch in.Decision {
		case ChatDecisionYes, ChatDecisionAlways, ChatDecisionNo:
		default:
			return fmt.Errorf("%w: unknown decision %q", ErrInvalidChatInput, in.Decision)
		}
	case ChatInputReply:
		if err := in.validateReply(); err != nil {
			return err
		}
	case ChatInputModel:
		if _, _, ok := ParseModelName(in.Model); !ok {
			return fmt.Errorf("%w: model %q is not provider/model", ErrInvalidChatInput, in.Model)
		}
		if in.Effort != "" && !slices.Contains(EffortLevels[:], in.Effort) {
			return fmt.Errorf("%w: unknown effort %q", ErrInvalidChatInput, in.Effort)
		}
	case ChatInputResume:
		if in.Conversation == "" {
			return fmt.Errorf("%w: resume names no conversation", ErrInvalidChatInput)
		}
	case ChatInputRename:
		switch n := utf8.RuneCountInString(strings.TrimSpace(in.Text)); {
		case n == 0:
			return fmt.Errorf("%w: the title is blank", ErrInvalidChatInput)
		case n > MaxChatTitle:
			return fmt.Errorf("%w: the title is over %d characters", ErrInvalidChatInput, MaxChatTitle)
		}
	case ChatInputMode:
		if in.Mode != ChatModeAsk && in.Mode != ChatModeAuto {
			return fmt.Errorf("%w: unknown mode %q", ErrInvalidChatInput, in.Mode)
		}
	case ChatInputEffort:
		if in.Effort != "" && !slices.Contains(EffortLevels[:], in.Effort) {
			return fmt.Errorf("%w: unknown effort %q", ErrInvalidChatInput, in.Effort)
		}
	case ChatInputInterrupt, ChatInputRetry, ChatInputNew, ChatInputResumeQueue:
	case ChatInputCompact:
		if in.Text != "" {
			return fmt.Errorf("%w: compact takes no text", ErrInvalidChatInput)
		}
	case ChatInputStopTask:
		if in.ID == "" {
			return fmt.Errorf("%w: stop names no task", ErrInvalidChatInput)
		}
	default:
		return fmt.Errorf("%w: unknown kind %q", ErrInvalidChatInput, in.Kind)
	}
	if in.SaveDefault && in.Kind != ChatInputModel {
		return fmt.Errorf("%w: only a model can be saved as the default", ErrInvalidChatInput)
	}
	return nil
}

// MarshalJSON writes Entries and Queue as [] when they are empty.
func (s ChatSnapshot) MarshalJSON() ([]byte, error) {
	type wire ChatSnapshot
	if s.Entries == nil {
		s.Entries = []ChatEntry{}
	}
	if s.Queue == nil {
		s.Queue = []string{}
	}
	return json.Marshal(wire(s))
}

// Type implements Message.
func (*ChatSnapshot) Type() MsgType { return TypeChatSnapshot }
func (*ChatSnapshot) message()      {}

// Type implements Message.
func (*ChatEvent) Type() MsgType { return TypeChatEvent }
func (*ChatEvent) message()      {}

// Type implements Message.
func (*ChatInput) Type() MsgType { return TypeChatInput }
func (*ChatInput) message()      {}
