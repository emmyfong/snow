package convstore

import (
	"time"
)

// MaxTaskIntent is the most bytes of the original request that a task record keeps.
const MaxTaskIntent = 16 << 10

// TaskState is Snow's observed state for one conversation. Each record is a
// complete snapshot; the last record in the file is current.
type TaskState struct {
	At      time.Time `json:"at"`
	Intent  string    `json:"intent"`
	Pending []string  `json:"pending,omitempty"`
	Turns   int       `json:"turns"`
	Outcome string    `json:"outcome,omitempty"`
}

// Type implements Record.
func (*TaskState) Type() Type { return TypeTaskState }

// RuntimeSession binds a conversation to an opaque runtime session identity.
// The last record in the file is current.
type RuntimeSession struct {
	At      time.Time `json:"at"`
	Version string    `json:"version,omitempty"`
	Session string    `json:"session"`
}

// Type implements Record.
func (*RuntimeSession) Type() Type { return TypeRuntimeSession }

// LastTaskState returns the latest task record, or nil when none was saved.
func (c *Conversation) LastTaskState() *TaskState {
	for i := len(c.Records) - 1; i >= 0; i-- {
		if state, ok := c.Records[i].(*TaskState); ok {
			stateCopy := *state
			stateCopy.Pending = append([]string(nil), state.Pending...)
			return &stateCopy
		}
	}
	return nil
}

// LastRuntimeSession returns the latest runtime session record, or nil when none was saved.
func (c *Conversation) LastRuntimeSession() *RuntimeSession {
	for i := len(c.Records) - 1; i >= 0; i-- {
		if session, ok := c.Records[i].(*RuntimeSession); ok {
			sessionCopy := *session
			return &sessionCopy
		}
	}
	return nil
}
