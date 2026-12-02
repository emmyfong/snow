package server

import "github.com/emmyfong/snow/internal/agent"

// conversation is the server's chat control boundary. The direct-API agent
// implements it itself; an external runtime adapter translates these controls
// without pretending to be a provider or importing the server.
type conversation interface {
	ID() string
	Agent() agent.ID
	Mode() agent.Mode
	Idle() bool
	Send(string) error
	// SendPeer sends a message from another agent; the agent acknowledges
	// the turn with the message ID. DropPeer removes one that still waits
	// in the recipient's queue and reports whether one did.
	SendPeer(text, id string) error
	// AllowPeers lifts the refusal that a user interrupt sets for peer
	// messages. The message service calls it when the user resumes an
	// exchange.
	AllowPeers() error
	DropPeer(id string) (bool, error)
	Answer(agent.Answer) error
	Reply(agent.QuestionReply) error
	Interrupt() error
	Retry() error
	SwitchModel(string, string) error
	Rename(string) error
	SetMode(agent.Mode) error
	Close() error
}
