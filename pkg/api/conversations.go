package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// ErrInvalidConversationList is returned by ConversationListRequest.Validate.
var ErrInvalidConversationList = errors.New("api: invalid conversation list request")

// Conversation list scopes.
const (
	ConversationScopeSession = "session"
	ConversationScopeFolder  = "folder"
	ConversationScopeAll     = "all"
)

// ConversationListRequest asks for the past conversations of a chat pane:
// those of its session, folder, or all folders. The server answers
// with a ConversationList.
type ConversationListRequest struct {
	Pane  int    `json:"pane"`
	All   bool   `json:"all,omitempty"` // legacy folder/all toggle
	Scope string `json:"scope,omitempty"`
}

// Validate checks that r names a pane and a known scope.
func (r *ConversationListRequest) Validate() error {
	if r.Pane <= 0 {
		return fmt.Errorf("%w: no pane", ErrInvalidConversationList)
	}
	switch r.EffectiveScope() {
	case ConversationScopeSession, ConversationScopeFolder, ConversationScopeAll:
		return nil
	default:
		return fmt.Errorf("%w: unknown scope %q", ErrInvalidConversationList, r.Scope)
	}
}

// EffectiveScope resolves the scope of both current and older requests.
func (r ConversationListRequest) EffectiveScope() string {
	return listScope(r.Scope, r.All)
}

// ConversationList is the server's answer to ConversationListRequest,
// newest first. Pane and All repeat the request's, so a client can drop an
// answer to a question it no longer asks.
type ConversationList struct {
	Pane  int                `json:"pane"`
	All   bool               `json:"all,omitempty"`
	Scope string             `json:"scope,omitempty"`
	Items []ConversationInfo `json:"items"`
	// Truncated counts the older conversations left out so the list fits a
	// frame. The newest are always kept.
	Truncated int `json:"truncated,omitempty"`
}

// ConversationInfo describes one past conversation.
type ConversationInfo struct {
	ID           string    `json:"id"`
	Session      string    `json:"session,omitempty"` // a session that opened the chat
	Runtime      string    `json:"runtime,omitempty"` // runtime that owns a separate transcript
	Title        string    `json:"title,omitempty"`   // the user's, else the start of the first message
	Folder       string    `json:"folder,omitempty"`
	Model        string    `json:"model,omitempty"` // "provider/model", the latest in the file
	LastActivity time.Time `json:"lastActivity"`
	Turns        int       `json:"turns,omitempty"` // user messages
	// Open says a pane shows the conversation now. Resuming it moves focus
	// to that pane.
	Open bool `json:"open,omitempty"`
	// Err is why the file cannot be read; the file is kept and can be
	// listed but not resumed.
	Err string `json:"err,omitempty"`
}

// EffectiveScope resolves the scope of both current and older replies.
func (l ConversationList) EffectiveScope() string {
	return listScope(l.Scope, l.All)
}

func listScope(scope string, all bool) string {
	if scope != "" {
		return scope
	}
	if all {
		return ConversationScopeAll
	}
	return ConversationScopeFolder
}

// MarshalJSON writes Items as [] when it is empty.
func (l ConversationList) MarshalJSON() ([]byte, error) {
	type wire ConversationList
	if l.Items == nil {
		l.Items = []ConversationInfo{}
	}
	return json.Marshal(wire(l))
}

// Type implements Message.
func (*ConversationListRequest) Type() MsgType { return TypeConversationListRequest }
func (*ConversationListRequest) message()      {}

// Type implements Message.
func (*ConversationList) Type() MsgType { return TypeConversationList }
func (*ConversationList) message()      {}
