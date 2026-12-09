package api

import (
	"errors"
	"fmt"
	"strconv"
)

// Command operations. Pane operations take a pane ID as Target; window
// operations take a window index, which counts from 0 as in tmux. Each
// operation's arguments are listed with it.
const (
	OpSplit        = "split"           // dir; optional profile, folder, kind, agent
	OpClose        = "close"           // close pane Target; optional worktree
	OpResize       = "resize"          // dir, cells: move Target's edge on side dir
	OpToggleIDE    = "toggle-ide-pane" // toggle the terminal or chat identified by Target
	OpZoom         = "zoom"            // toggle zoom on Target
	OpSwap         = "swap"            // dir or with: swap Target with another pane
	OpMove         = "move"            // dir; optional with: put Target beside a pane or on a window edge
	OpFocus        = "focus"           // optional dir: focus Target, or its neighbor
	OpEven         = "even"            // even out the row or column holding Target
	OpNewWindow    = "new-window"      // optional profile, folder, kind, host-shell
	OpRenameWindow = "rename-window"   // name
	OpSelectWindow = "select-window"   // show window Target
	OpNextWindow   = "next-window"
	OpPrevWindow   = "prev-window"
	OpCloseWindow  = "close-window" // close window Target and its panes
	// OpAgentNew starts a Claude Code agent from pane Target in a new
	// window: profile; optional folder, branch, role. In a git repository
	// the agent gets its own worktree on a new branch.
	OpAgentNew = "agent-new"
	// OpOpen opens a pane of kind beside pane Target, or focuses the pane
	// of that kind its window already has.
	OpOpen = "open" // kind
	// OpLayout arranges the window holding pane Target as a preset from
	// LayoutPresets.
	OpLayout = "layout" // name
	// OpOpenFile shows path in the viewer in the window that holds pane
	// Target, at an optional one-based line and with optional preview.
	OpOpenFile = "open-file" // path; optional line, preview
	// OpDeliverMessage delivers the queued agent message named by
	// ArgMessage, under the user's explicit action.
	OpDeliverMessage = "deliver-message" // message
	// OpResumeChain activates the paused message exchange named by
	// ArgChain again and resets its automatic turn count.
	OpResumeChain = "resume-chain" // chain
)

// LayoutPreset is one window arrangement that OpLayout applies.
type LayoutPreset struct {
	Name string // the value of ArgName
	Desc string // what a picker shows
}

// LayoutPresets lists the presets in the order a picker shows them. A
// preset reuses each pane of a kind it holds, opens the kinds the window
// lacks, skips kinds the server cannot open, and moves the panes it does
// not hold to a new background window named after its first moved pane.
var LayoutPresets = []LayoutPreset{
	{Name: "ide", Desc: "Files and viewer, with terminal and chat"},
	{Name: "focus", Desc: "The chat alone"},
	{Name: "review", Desc: "The viewer beside the chat"},
}

// Command argument keys.
const (
	ArgDir     = "dir"
	ArgWith    = "with"    // the pane beside a move, or the pane to swap with
	ArgProfile = "profile" // a name from ProfileList; empty means the default
	ArgFolder  = "folder"  // empty means the target pane's folder
	ArgCells   = "cells"   // a positive whole number
	ArgName    = "name"
	ArgKind    = "kind" // a name from PaneKinds; empty means PaneTerminal
	// ArgAgent asks a split for an agent's terminal pane in place of a
	// profile: the server picks the agent's profile that fits the target
	// pane, for example the one inside the same WSL distribution. When it
	// finds none, it answers with a command-failed Error that says how to
	// install the agent. Only AgentClaude is known.
	ArgAgent = "agent"
	// ArgBranch names the new branch of an agent's worktree. Empty means
	// agent/<n>, with the lowest n that has no branch.
	ArgBranch = "branch"
	// ArgWorktree is WorktreeRemove on a close of an agent's pane to
	// remove its worktree too. The branch is kept, and a worktree with
	// changes is kept.
	ArgWorktree = "worktree"
	// ArgRole names a role from ProfileList.Roles for a new agent.
	ArgRole = "role"
	// ArgHostShell asks a new window to use the shell under its inherited
	// profile, such as Claude Code or a configured command.
	ArgHostShell = "host-shell"
	// ArgMessage names an agent message for OpDeliverMessage.
	ArgMessage = "message"
	// ArgChain names a message exchange for OpResumeChain.
	ArgChain = "chain"
	// ArgCheckFolder, set to "true" on a new window, makes the server refuse
	// a folder that lies in another environment than the profile. Only the
	// new-session dialog sends it. The pane picker omits it and opens the
	// folder as before.
	ArgCheckFolder = "check-folder"
)

// WorktreeRemove is the ArgWorktree value that removes the worktree.
const WorktreeRemove = "remove"

// Agents for ArgAgent.
const (
	AgentClaude = "claude" // Claude Code
)

// Directions for ArgDir.
const (
	DirLeft  = "left"
	DirRight = "right"
	DirUp    = "up"
	DirDown  = "down"
)

// ErrInvalidCommand is returned by Command.Validate.
var ErrInvalidCommand = errors.New("api: invalid command")

// Validate checks that c names a known operation with the target and
// arguments it needs. Servers call it before acting on a Command.
func (c *Command) Validate() error {
	needTarget := func() error {
		if c.Target <= 0 {
			return fmt.Errorf("%w: %s needs a target", ErrInvalidCommand, c.Op)
		}
		return nil
	}
	needWindow := func() error {
		if c.Target < 0 {
			return fmt.Errorf("%w: %s needs a window index of 0 or more", ErrInvalidCommand, c.Op)
		}
		return nil
	}
	needDir := func(optional bool) error {
		d, ok := c.Args[ArgDir]
		if !ok && optional {
			return nil
		}
		switch d {
		case DirLeft, DirRight, DirUp, DirDown:
			return nil
		}
		return fmt.Errorf("%w: %s needs a dir of left, right, up, or down", ErrInvalidCommand, c.Op)
	}
	if v, ok := c.Args[ArgHostShell]; ok && (c.Op != OpNewWindow || v != "true" || c.Args[ArgKind] != "" && c.Args[ArgKind] != PaneTerminal) {
		return fmt.Errorf("%w: %s cannot take host-shell %q", ErrInvalidCommand, c.Op, v)
	}
	if v, ok := c.Args[ArgCheckFolder]; ok && (c.Op != OpNewWindow || v != "true") {
		return fmt.Errorf("%w: %s cannot take check-folder %q", ErrInvalidCommand, c.Op, v)
	}
	if k, ok := c.Args[ArgKind]; ok {
		if err := CheckKind(k); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidCommand, err)
		}
	}
	if w, ok := c.Args[ArgWorktree]; ok && (w != WorktreeRemove || c.Op != OpClose) {
		return fmt.Errorf("%w: %s cannot take worktree %q", ErrInvalidCommand, c.Op, w)
	}
	for _, arg := range []string{ArgBranch, ArgRole} {
		if _, ok := c.Args[arg]; ok && c.Op != OpAgentNew {
			return fmt.Errorf("%w: %s cannot take %s", ErrInvalidCommand, c.Op, arg)
		}
	}
	if a, ok := c.Args[ArgAgent]; ok {
		if a != AgentClaude || c.Op != OpSplit {
			return fmt.Errorf("%w: %s cannot take agent %q", ErrInvalidCommand, c.Op, a)
		}
		// The server picks the agent's profile, and an agent runs in a
		// terminal pane.
		if _, set := c.Args[ArgProfile]; set || c.Args[ArgKind] != "" && c.Args[ArgKind] != PaneTerminal {
			return fmt.Errorf("%w: an agent takes no profile and no kind but terminal", ErrInvalidCommand)
		}
	}
	switch c.Op {
	case OpSplit:
		return errors.Join(needTarget(), needDir(false))
	case OpMove, OpSwap:
		_, named := c.Args[ArgWith]
		if !named {
			return errors.Join(needTarget(), needDir(false))
		}
		if c.With() <= 0 {
			return fmt.Errorf("%w: %s needs a positive pane in with", ErrInvalidCommand, c.Op)
		}
		if c.Op == OpMove {
			if c.Target == c.With() {
				return fmt.Errorf("%w: a pane cannot move beside itself", ErrInvalidCommand)
			}
			return errors.Join(needTarget(), needDir(false))
		}
		if _, supplied := c.Args[ArgDir]; supplied {
			return fmt.Errorf("%w: swap takes with or dir", ErrInvalidCommand)
		}
		return needTarget()
	case OpResize:
		if err := errors.Join(needTarget(), needDir(false)); err != nil {
			return err
		}
		if c.Cells() <= 0 {
			return fmt.Errorf("%w: resize needs a positive cells", ErrInvalidCommand)
		}
		return nil
	case OpFocus:
		return errors.Join(needTarget(), needDir(true))
	case OpClose, OpZoom, OpEven, OpToggleIDE:
		return needTarget()
	case OpSelectWindow, OpCloseWindow:
		return needWindow()
	case OpRenameWindow:
		if c.Args[ArgName] == "" {
			return fmt.Errorf("%w: rename-window needs a name", ErrInvalidCommand)
		}
		return needWindow()
	case OpNewWindow, OpNextWindow, OpPrevWindow:
		return nil
	case OpAgentNew:
		if c.Args[ArgProfile] == "" {
			return fmt.Errorf("%w: agent-new needs a profile", ErrInvalidCommand)
		}
		return needTarget()
	case OpLayout:
		if c.Args[ArgName] == "" {
			return fmt.Errorf("%w: layout needs a name", ErrInvalidCommand)
		}
		return needTarget()
	case OpOpen:
		if c.Args[ArgKind] == "" {
			return fmt.Errorf("%w: open needs a kind", ErrInvalidCommand)
		}
		if _, set := c.Args[ArgAgent]; set {
			return fmt.Errorf("%w: open takes no agent", ErrInvalidCommand)
		}
		return needTarget()
	case OpOpenFile:
		if c.Args[ArgPath] == "" {
			return fmt.Errorf("%w: open-file needs a path", ErrInvalidCommand)
		}
		if preview, ok := c.Args[ArgPreview]; ok && preview != "1" {
			return fmt.Errorf("%w: open-file preview must be 1", ErrInvalidCommand)
		}
		if _, ok := c.Args[ArgLine]; ok {
			line, err := strconv.Atoi(c.Args[ArgLine])
			if err != nil || line < 1 {
				return fmt.Errorf("%w: open-file line %q must be a positive whole number", ErrInvalidCommand, c.Args[ArgLine])
			}
		}
		return needTarget()
	case OpDeliverMessage:
		if c.Args[ArgMessage] == "" {
			return fmt.Errorf("%w: deliver-message needs a message", ErrInvalidCommand)
		}
		return nil
	case OpResumeChain:
		if c.Args[ArgChain] == "" {
			return fmt.Errorf("%w: resume-chain needs a chain", ErrInvalidCommand)
		}
		return nil
	}
	return fmt.Errorf("%w: unknown op %q", ErrInvalidCommand, c.Op)
}

// Cells returns the cells argument, or 0 when it is missing or not a whole
// number.
func (c *Command) Cells() int {
	n, err := strconv.Atoi(c.Args[ArgCells])
	if err != nil {
		return 0
	}
	return n
}

// With returns the named pane, or zero when with is absent or invalid.
func (c *Command) With() int {
	n, err := strconv.Atoi(c.Args[ArgWith])
	if err != nil || n <= 0 {
		return 0
	}
	return n
}
