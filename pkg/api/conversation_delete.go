package api

import "errors"

// ErrInvalidConversationDelete is returned by ConversationDelete.Validate.
var ErrInvalidConversationDelete = errors.New("api: delete requires a request and conversation ID")

// ConversationDelete asks the server to delete a saved conversation.
type ConversationDelete struct {
	RequestID string `json:"requestID"`
	ID        string `json:"id"`
}

// Validate checks that the request can be matched to its reply and names a chat.
func (r *ConversationDelete) Validate() error {
	if r.RequestID == "" || r.ID == "" {
		return ErrInvalidConversationDelete
	}
	return nil
}

// ConversationDeleted reports the successful removal of the saved copy.
type ConversationDeleted struct {
	RequestID string `json:"requestID"`
	ID        string `json:"id"`
}

// Type implements Message.
func (*ConversationDelete) Type() MsgType { return TypeConversationDelete }
func (*ConversationDelete) message()      {}

// Type implements Message.
func (*ConversationDeleted) Type() MsgType { return TypeConversationDeleted }
func (*ConversationDeleted) message()      {}
