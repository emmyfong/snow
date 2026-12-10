package api

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxSessionName bounds a session name, in bytes.
const MaxSessionName = 64

// ReservedSessionNames are commands that cannot also name an attachable session.
var ReservedSessionNames = [...]string{"version", "update", "help", "server", "hook", "mcp", "auth", "claude"}

// ErrInvalidSessionRequest is returned by the Validate methods of the
// session requests (Attach, KillSession, and RenameSession).
var ErrInvalidSessionRequest = errors.New("api: invalid session request")

// Detach leaves the attached session without closing the connection; the
// session keeps running. The server answers with a SessionList, as it does
// for any client that has not attached, so the client can show the home
// page.
type Detach struct{}

// KillSession ends a session and every program in it. Clients attached to
// it receive an Error with CodeSessionEnded and stay connected, detached. The server answers the sender
// with an Error when there is no such session.
type KillSession struct {
	Session     string `json:"session"`
	DeleteChats bool   `json:"deleteChats,omitempty"`
}

// RenameSession renames session Session to Name. Clients attached to it
// receive a Layout with the new name. The server answers with an Error when
// the session does not exist or the name is taken.
type RenameSession struct {
	Session string `json:"session"`
	Name    string `json:"name"`
}

// Validate checks the session name when one is given, by the rules of
// ValidSessionName, that Pane is not negative, and that FirstKind is a
// terminal, chat, or the server default. An empty name asks for
// a numbered session.
func (a *Attach) Validate() error {
	if a.FirstKind != "" && a.FirstKind != PaneTerminal && a.FirstKind != PaneChat {
		return fmt.Errorf("%w: first pane kind %q", ErrInvalidSessionRequest, a.FirstKind)
	}
	if a.Pane < 0 {
		return fmt.Errorf("%w: pane %d", ErrInvalidSessionRequest, a.Pane)
	}
	if a.Session == "" {
		return nil
	}
	return ValidSessionName(a.Session)
}

// Validate checks that the request names a session.
func (k *KillSession) Validate() error {
	if k.Session == "" {
		return fmt.Errorf("%w: no session given", ErrInvalidSessionRequest)
	}
	return nil
}

// Validate checks that the request names a session and that the new name
// passes ValidNewSessionName.
func (r *RenameSession) Validate() error {
	if r.Session == "" {
		return fmt.Errorf("%w: no session given", ErrInvalidSessionRequest)
	}
	return ValidNewSessionName(r.Name)
}

// ValidNewSessionName checks a name used to create or rename a session.
// Existing sessions may retain names that no longer pass this check.
func ValidNewSessionName(name string) error {
	if err := ValidSessionName(name); err != nil {
		return err
	}
	switch {
	case strings.ContainsAny(name, `/\`):
		return fmt.Errorf("%w: the name cannot contain / or \\", ErrInvalidSessionRequest)
	case strings.HasPrefix(name, "-"):
		return fmt.Errorf("%w: the name cannot start with -", ErrInvalidSessionRequest)
	}
	for _, reserved := range ReservedSessionNames {
		if name == reserved {
			return fmt.Errorf("%w: %q is a snow command", ErrInvalidSessionRequest, name)
		}
	}
	return nil
}

// ValidSessionName checks the basic, legacy-compatible session name rules.
func ValidSessionName(name string) error {
	switch {
	case name == "":
		return fmt.Errorf("%w: the name is empty", ErrInvalidSessionRequest)
	case len(name) > MaxSessionName:
		return fmt.Errorf("%w: the name is longer than %d bytes", ErrInvalidSessionRequest, MaxSessionName)
	case !utf8.ValidString(name):
		return fmt.Errorf("%w: the name is not valid UTF-8", ErrInvalidSessionRequest)
	case strings.TrimSpace(name) != name:
		return fmt.Errorf("%w: the name starts or ends with a space", ErrInvalidSessionRequest)
	case strings.IndexFunc(name, unicode.IsControl) >= 0:
		return fmt.Errorf("%w: the name has a control character", ErrInvalidSessionRequest)
	}
	return nil
}

// Type implements Message.
func (*Detach) Type() MsgType { return TypeDetach }
func (*Detach) message()      {}

// Type implements Message.
func (*KillSession) Type() MsgType { return TypeKillSession }
func (*KillSession) message()      {}

// Type implements Message.
func (*RenameSession) Type() MsgType { return TypeRenameSession }
func (*RenameSession) message()      {}

// Shutdown asks the server to save every session and exit, so a newer
// client can start its own version. The server accepts it right after the
// handshake even when the protocols differ; its type number never changes,
// so every later server understands it.
type Shutdown struct{}

// Type implements Message.
func (*Shutdown) Type() MsgType { return TypeShutdown }
func (*Shutdown) message()      {}
