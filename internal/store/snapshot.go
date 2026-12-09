// Package store saves sessions to disk so they survive a reboot or a server
// crash. Each session is one JSON file, written atomically. A Saver batches
// rapid changes into one write.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// Version is the snapshot format version that Save writes. Load rejects
// files with a newer or missing version, and reads every older one.
//
// Format 2 adds Pane.Kind and Pane.Conversation. A reader of format 1 would
// turn a chat pane into a shell, so it must refuse the file instead.
const Version = 2

// KindChat is the Pane.Kind of a chat pane. A pane with no kind, as every
// pane of a format 1 file, is a terminal.
const KindChat = "chat"

// MaxScrollback is how many scrollback lines Save keeps per pane: the last
// ones, the newest at the end.
const MaxScrollback = 2000

// Snapshot is everything needed to rebuild one session.
type Snapshot struct {
	Version int       `json:"version"`
	Name    string    `json:"name"`
	Saved   time.Time `json:"saved"` // set by Save
	Active  int       `json:"active"`
	Windows []Window  `json:"windows"`
	Chats   []string  `json:"chats,omitempty"` // most recently opened first
}

// Window is one window of a session.
type Window struct {
	CompactIDE   bool   `json:"compactIDE,omitempty"`
	ShowTerminal bool   `json:"showTerminal,omitempty"`
	ShowChat     bool   `json:"showChat,omitempty"`
	Index        int    `json:"index"` // the window's number, as the status bar shows it
	Name         string `json:"name"`
	// Layout is the window's layout tree, encoded by internal/layout. The
	// store does not read it.
	Layout  json.RawMessage `json:"layout,omitempty"`
	Focused int             `json:"focused,omitempty"` // ID of the focused pane
	Panes   []Pane          `json:"panes"`
}

// Pane is one pane of a window. ID matches the pane's leaf in the layout.
type Pane struct {
	ID int `json:"id"`
	// Kind is KindChat for a chat pane, a side pane kind's name, and
	// empty for a terminal. A reader without that side kind opens a
	// terminal in its place.
	Kind    string `json:"kind,omitempty"`
	Profile string `json:"profile"` // the shell profile's name
	Folder  string `json:"folder,omitempty"`
	// Conversation is the ID of the conversation file a chat pane shows, or
	// that a side pane follows. It is empty for a terminal and for a side
	// pane that follows none.
	Conversation string `json:"conversation,omitempty"`
	// Viewer holds the files open in a viewer pane.
	Viewer *ViewerTabs `json:"viewer,omitempty"`
	// Worktree and Branch are the git worktree Snow made for a terminal
	// pane's agent, and its branch. Empty for other panes. A reader that
	// does not know them keeps the pane and loses only the link.
	Worktree string `json:"worktree,omitempty"`
	Branch   string `json:"branch,omitempty"`
	// Role is the table name of the role the agent started with; empty
	// for none.
	Role string `json:"role,omitempty"`
	// Scrollback holds a terminal pane's last lines, oldest first, with
	// styles as ANSI escape sequences: its history, the scrollback then the
	// screen. A chat pane has none.
	Scrollback []string `json:"scrollback,omitempty"`
}

// ViewerTabs is the saved tab order and the index of the shown file.
type ViewerTabs struct {
	Tabs   []ViewerTab `json:"tabs"`
	Active int         `json:"active"`
}

// ViewerTab stores a folder-relative path and its preview flag.
type ViewerTab struct {
	Path    string `json:"path"`
	Preview bool   `json:"preview,omitempty"`
}

// DecodeError reports a snapshot file that cannot be read back: bad JSON,
// a missing or newer version, or no session name.
type DecodeError struct {
	Path string // empty when the data did not come from a file
	Err  error
}

func (e *DecodeError) Error() string {
	if e.Path == "" {
		return "decode snapshot: " + e.Err.Error()
	}
	return fmt.Sprintf("decode snapshot %s: %v", e.Path, e.Err)
}

// Unwrap returns the underlying error.
func (e *DecodeError) Unwrap() error { return e.Err }

// encode stamps the format version and keeps the last MaxScrollback lines of
// each pane. It does not change the caller's slices.
func encode(s Snapshot) ([]byte, error) {
	s.Version = Version
	windows := make([]Window, len(s.Windows))
	for i, w := range s.Windows {
		panes := make([]Pane, len(w.Panes))
		for j, p := range w.Panes {
			if n := len(p.Scrollback); n > MaxScrollback {
				p.Scrollback = p.Scrollback[n-MaxScrollback:]
			}
			panes[j] = p
		}
		w.Panes = panes
		windows[i] = w
	}
	s.Windows = windows
	b, err := json.Marshal(s)
	if err != nil {
		return nil, fmt.Errorf("encode snapshot %q: %w", s.Name, err)
	}
	return b, nil
}

// ErrNewerVersion means a snapshot was saved by a newer Snow, in a format
// this one cannot read. The file is not broken: it stays for that version.
var ErrNewerVersion = errors.New("saved by a newer snow")

// Limits on a snapshot read back, so a damaged or hand-made file cannot
// start thousands of shells or exhaust memory. Real sessions stay far
// below them.
const (
	maxFileSize = 64 << 20
	maxWindows  = 64
	maxPanes    = 64 // per window
)

func decode(b []byte) (Snapshot, error) {
	var s Snapshot
	if err := json.Unmarshal(b, &s); err != nil {
		return Snapshot{}, &DecodeError{Err: err}
	}
	switch {
	case s.Version == 0:
		return Snapshot{}, &DecodeError{Err: errors.New("no format version")}
	case s.Version > Version:
		return Snapshot{}, fmt.Errorf("%w: format %d, this one reads up to %d", ErrNewerVersion, s.Version, Version)
	case s.Name == "" || strings.IndexFunc(s.Name, unicode.IsControl) >= 0:
		return Snapshot{}, &DecodeError{Err: errors.New("no usable session name")}
	case len(s.Windows) > maxWindows:
		return Snapshot{}, &DecodeError{Err: fmt.Errorf("%d windows, more than %d", len(s.Windows), maxWindows)}
	}
	for i := range s.Windows {
		w := &s.Windows[i]
		if len(w.Panes) > maxPanes {
			return Snapshot{}, &DecodeError{Err: fmt.Errorf("%d panes in a window, more than %d", len(w.Panes), maxPanes)}
		}
		for j := range w.Panes {
			if lines := w.Panes[j].Scrollback; len(lines) > MaxScrollback {
				w.Panes[j].Scrollback = lines[len(lines)-MaxScrollback:]
			}
		}
	}
	return s, nil
}
