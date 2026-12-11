package api

import (
	"encoding/json"
	"errors"
	"fmt"
)

// MaxFolderMatches bounds the folder names in a completion response.
const MaxFolderMatches = 50

// ErrInvalidFolderCompleteRequest means a request cannot be matched to a
// current folder field.
var ErrInvalidFolderCompleteRequest = errors.New("api: invalid folder completion request")

// FolderCompleteRequest asks the server to complete the last folder name in
// Text for Profile's environment.
type FolderCompleteRequest struct {
	RequestID string `json:"requestId"`
	Profile   string `json:"profile,omitempty"`
	Text      string `json:"text"`
}

// Validate checks the identity and text used to match a completion reply.
func (r *FolderCompleteRequest) Validate() error {
	if r.RequestID == "" || r.Text == "" {
		return fmt.Errorf("%w: missing request ID or folder text", ErrInvalidFolderCompleteRequest)
	}
	return nil
}

// Type implements Message.
func (*FolderCompleteRequest) Type() MsgType { return TypeFolderCompleteRequest }
func (*FolderCompleteRequest) message()      {}

// FolderCompletion answers FolderCompleteRequest. Text repeats the input so
// the client can ignore a late answer for a folder it no longer shows.
type FolderCompletion struct {
	RequestID string   `json:"requestId"`
	Text      string   `json:"text"`
	Matches   []string `json:"matches"`
	Err       string   `json:"err,omitempty"`
}

// MarshalJSON writes Matches as [] when it is empty.
func (m FolderCompletion) MarshalJSON() ([]byte, error) {
	type wire struct {
		RequestID string   `json:"requestId"`
		Text      string   `json:"text"`
		Matches   []string `json:"matches"`
		Err       string   `json:"err,omitempty"`
	}
	matches := m.Matches
	if matches == nil {
		matches = []string{}
	}
	return json.Marshal(wire{RequestID: m.RequestID, Text: m.Text, Matches: matches, Err: m.Err})
}

// Type implements Message.
func (*FolderCompletion) Type() MsgType { return TypeFolderCompletion }
func (*FolderCompletion) message()      {}
