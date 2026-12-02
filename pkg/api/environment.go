package api

// EnvironmentListRequest asks for the environments a new session can use.
// Folder is the folder the dialog starts with.
type EnvironmentListRequest struct {
	RequestID string `json:"requestId,omitempty"`
	Folder    string `json:"folder,omitempty"`
}

// Validate accepts every request. An empty Folder selects no environment.
func (*EnvironmentListRequest) Validate() error { return nil }

// Type implements Message.
func (*EnvironmentListRequest) Type() MsgType { return TypeEnvironmentListRequest }
func (*EnvironmentListRequest) message()      {}

// Environment is one place a new session can run.
type Environment struct {
	Label   string `json:"label"`
	Profile string `json:"profile"`
	Distro  string `json:"distro,omitempty"`
}

// EnvironmentList answers EnvironmentListRequest. Options lists This machine
// first, then each WSL distribution. Selected is the folder's option, or zero.
type EnvironmentList struct {
	RequestID string        `json:"requestId,omitempty"`
	Options   []Environment `json:"options"`
	Selected  int           `json:"selected"`
}

// Type implements Message.
func (*EnvironmentList) Type() MsgType { return TypeEnvironmentList }
func (*EnvironmentList) message()      {}
