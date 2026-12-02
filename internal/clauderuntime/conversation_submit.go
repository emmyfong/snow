package clauderuntime

import "github.com/emmyfong/snow/pkg/api"

// Input validates a current chat control and queues its I/O without blocking
// the controller. A later delivery failure is reported as an event, never retried.
func (c *Conversation) Input(input api.ChatInput) error {
	if input.Agent != "" && input.Agent != c.agent {
		return ErrRequest
	}
	input.Agent, input.Pane = c.agent, 1
	if err := input.Validate(); err != nil {
		return err
	}
	reply := make(chan error, 1)
	command := conversationCommand{input: input, reply: reply}
	select {
	case c.commands <- command:
	case <-c.done:
		return ErrClosed
	}
	select {
	case err := <-reply:
		return err
	case <-c.done:
		return ErrClosed
	}
}
