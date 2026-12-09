package api

// MaxEditBytes bounds editable file contents before wire encoding.
const MaxEditBytes = 512 << 10

// CodeChangedOnDisk reports a save whose original file is missing or changed.
const CodeChangedOnDisk = "changed-on-disk"

// FileTextRequest asks for a complete editable file.
type FileTextRequest struct {
	RequestID string `json:"requestId"`
	Pane      int    `json:"pane"`
	Path      string `json:"path"`
}

// Type implements Message.
func (*FileTextRequest) Type() MsgType { return TypeFileTextRequest }
func (*FileTextRequest) message()      {}

// FileText returns normalized file bytes or a read-only reason.
type FileText struct {
	RequestID string `json:"requestId"`
	Pane      int    `json:"pane"`
	Path      string `json:"path"`
	Text      []byte `json:"text,omitempty"`
	Hash      string `json:"hash,omitempty"`
	CRLF      bool   `json:"crlf,omitempty"`
	ReadOnly  string `json:"readOnly,omitempty"`
}

// Type implements Message.
func (*FileText) Type() MsgType { return TypeFileText }
func (*FileText) message()      {}

// FileSave requests a save conditional on the original hash.
type FileSave struct {
	RequestID string `json:"requestId"`
	Pane      int    `json:"pane"`
	Path      string `json:"path"`
	Text      []byte `json:"text"`
	BaseHash  string `json:"baseHash"`
}

// Type implements Message.
func (*FileSave) Type() MsgType { return TypeFileSave }
func (*FileSave) message()      {}

// FileSaved reports the result of a conditional save.
type FileSaved struct {
	RequestID string `json:"requestId"`
	Pane      int    `json:"pane"`
	Path      string `json:"path"`
	Hash      string `json:"hash,omitempty"`
	Code      string `json:"code,omitempty"`
	Error     string `json:"error,omitempty"`
}

// Type implements Message.
func (*FileSaved) Type() MsgType { return TypeFileSaved }
func (*FileSaved) message()      {}
