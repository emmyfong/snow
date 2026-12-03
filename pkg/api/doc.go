// Package api defines the messages Snow's client and server exchange and how
// they are framed on the wire. It is the only public package: other clients,
// such as an editor extension, use it to talk to a Snow server.
//
// Every frame is a 4-byte big-endian payload length, a 1-byte message type,
// and a JSON payload.
//
// Compatibility rules:
//
//   - Adding a field or a message type keeps ProtocolVersion. Receivers ignore
//     unknown fields, and ReadFrame skips unknown message types.
//   - Removing or retyping a field, or changing what a message means, bumps
//     ProtocolVersion. A new message that changes what an old one, or a
//     closed connection, means also bumps it. Version 2 added the
//     session-ended Error, so a close without it now means a lost connection.
//     Version 3 added Errors that leave the session running (bad-command,
//     command-failed), which older clients treated as fatal. Version 6
//     sends SessionList to attached clients too; before, only clients that
//     had not attached got it. Version 7 adds chat panes: PaneInfo.Kind,
//     and ChatSnapshot, ChatEvent, and ChatInput. An older client would
//     draw a chat pane as an empty terminal.
//   - The frame header and required fields of Hello, Welcome, Error, and
//     Shutdown never change shape, so peers of any version can always detect
//     a mismatch, and a newer client can always ask an older server to stop.
//     Welcome can add optional capabilities. A client sends Attach.FirstKind
//     and Attach.SkipProjectLayout only when Welcome.SessionStartChoices is
//     true. Without it, explicit session choices must be refused before Attach.
//     Ordinary session creation and attachment remain available.
//   - Message types never change number once released.
//   - Arrays are never null; an empty array is [].
//   - A ChatEvent kind a receiver does not know is ignored, so adding an
//     event kind keeps ProtocolVersion.
//   - A new ChatInput kind keeps ProtocolVersion: a server that does not
//     know it answers with a command-failed Error, which leaves the session
//     running.
//   - A new pane kind keeps ProtocolVersion: SidePaneState and
//     SidePaneAction carry every side pane, with a state struct per kind.
//     An older client draws a pane of a kind it does not know as an empty
//     terminal, and the server ignores keys sent to it. A newer client shows
//     a placeholder.
//   - Pane IDs start at 1; 0 means none. Window indexes start at 0, as in
//     tmux.
package api

// ProtocolVersion changes when a client and server of different versions can
// no longer understand each other.
const ProtocolVersion = 7
