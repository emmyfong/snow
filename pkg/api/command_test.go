package api

import (
	"errors"
	"testing"
)

func TestCommandValidate(t *testing.T) {
	tests := []struct {
		cmd Command
		ok  bool
	}{
		{Command{Op: OpSplit, Target: 1, Args: map[string]string{ArgDir: DirRight}}, true},
		{Command{Op: OpSplit, Target: 1, Args: map[string]string{ArgDir: DirDown, ArgProfile: "Ubuntu", ArgFolder: "/src"}}, true},
		{Command{Op: OpSplit, Target: 1, Args: map[string]string{ArgDir: "sideways"}}, false},
		{Command{Op: OpSplit, Args: map[string]string{ArgDir: DirRight}}, false},
		{Command{Op: OpResize, Target: 1, Args: map[string]string{ArgDir: DirLeft, ArgCells: "5"}}, true},
		{Command{Op: OpResize, Target: 1, Args: map[string]string{ArgDir: DirLeft, ArgCells: "five"}}, false},
		{Command{Op: OpResize, Target: 1, Args: map[string]string{ArgDir: DirLeft, ArgCells: "0"}}, false},
		{Command{Op: OpFocus, Target: 1, Args: map[string]string{ArgDir: DirUp}}, true},
		{Command{Op: OpFocus, Target: 3}, true},
		{Command{Op: OpClose, Target: 2}, true},
		{Command{Op: OpZoom, Target: 2}, true},
		{Command{Op: OpEven, Target: 2}, true},
		{Command{Op: OpSwap, Target: 2, Args: map[string]string{ArgDir: DirRight}}, true},
		{Command{Op: OpSwap, Target: 2}, false},
		{Command{Op: OpNewWindow}, true},
		{Command{Op: OpNewWindow, Args: map[string]string{ArgHostShell: "true"}}, true},
		{Command{Op: OpNewWindow, Args: map[string]string{ArgHostShell: "false"}}, false},
		{Command{Op: OpNewWindow, Args: map[string]string{ArgHostShell: "true", ArgKind: PaneChat}}, false},
		{Command{Op: OpSplit, Target: 1, Args: map[string]string{ArgHostShell: "true"}}, false},
		{Command{Op: OpNewWindow, Args: map[string]string{ArgFolder: `C:\work`, ArgCheckFolder: "true"}}, true},
		{Command{Op: OpNewWindow, Args: map[string]string{ArgCheckFolder: "false"}}, false},
		{Command{Op: OpSplit, Target: 1, Args: map[string]string{ArgCheckFolder: "true"}}, false},
		{Command{Op: OpRenameWindow, Target: 1, Args: map[string]string{ArgName: "logs"}}, true},
		{Command{Op: OpRenameWindow, Target: 1}, false},
		{Command{Op: OpSelectWindow, Target: 2}, true},
		{Command{Op: OpSelectWindow}, true}, // window 0, the first
		{Command{Op: OpSelectWindow, Target: -1}, false},
		{Command{Op: OpRenameWindow, Args: map[string]string{ArgName: "dev"}}, true},
		{Command{Op: OpNextWindow}, true},
		{Command{Op: OpPrevWindow}, true},
		{Command{Op: OpCloseWindow, Target: 1}, true},
		{Command{Op: "explode", Target: 1}, false},
		{Command{Op: OpSplit, Target: 1, Args: map[string]string{ArgDir: DirRight, ArgAgent: AgentClaude, ArgFolder: "/src"}}, true},
		{Command{Op: OpSplit, Target: 1, Args: map[string]string{ArgDir: DirRight, ArgAgent: "gemini"}}, false},
		{Command{Op: OpNewWindow, Args: map[string]string{ArgAgent: AgentClaude}}, false},
		// An agent picks its own profile, and its pane is a terminal.
		{Command{Op: OpSplit, Target: 1, Args: map[string]string{ArgDir: DirRight, ArgAgent: AgentClaude, ArgProfile: "Ubuntu"}}, false},
		{Command{Op: OpSplit, Target: 1, Args: map[string]string{ArgDir: DirRight, ArgAgent: AgentClaude, ArgKind: PaneChat}}, false},
		{Command{Op: OpSplit, Target: 1, Args: map[string]string{ArgDir: DirRight, ArgAgent: AgentClaude, ArgKind: PaneTerminal}}, true},
		{Command{Op: OpAgentNew, Target: 1, Args: map[string]string{ArgProfile: "Claude Code", ArgBranch: "agent/2"}}, true},
		{Command{Op: OpAgentNew, Target: 1, Args: map[string]string{ArgProfile: "Claude Code"}}, true},
		{Command{Op: OpAgentNew, Target: 1}, false},
		{Command{Op: OpAgentNew, Args: map[string]string{ArgProfile: "Claude Code"}}, false},
		{Command{Op: OpClose, Target: 1, Args: map[string]string{ArgWorktree: WorktreeRemove}}, true},
		{Command{Op: OpClose, Target: 1, Args: map[string]string{ArgWorktree: "delete"}}, false},
		{Command{Op: OpCloseWindow, Target: 1, Args: map[string]string{ArgWorktree: WorktreeRemove}}, false},
		{Command{Op: OpAgentNew, Target: 1, Args: map[string]string{ArgProfile: "Claude Code", ArgBranch: "fix", ArgRole: "reviewer"}}, true},
		{Command{Op: OpSplit, Target: 1, Args: map[string]string{ArgDir: DirRight, ArgBranch: "fix"}}, false},
		{Command{Op: OpNewWindow, Args: map[string]string{ArgRole: "reviewer"}}, false},
		{Command{Op: OpSplit, Target: 1, Args: map[string]string{ArgDir: DirRight, ArgAgent: AgentClaude, ArgKind: "files"}}, false},
		// A well-formed kind passes; the server refuses one it does not have.
		{Command{Op: OpSplit, Target: 1, Args: map[string]string{ArgDir: DirRight, ArgKind: "files"}}, true},
		{Command{Op: OpNewWindow, Args: map[string]string{ArgKind: "Files"}}, false},
		{Command{Op: OpNewWindow, Args: map[string]string{ArgKind: ""}}, false},
		{Command{Op: OpOpen, Target: 1, Args: map[string]string{ArgKind: "files"}}, true},
		{Command{Op: OpLayout, Target: 1, Args: map[string]string{ArgName: "ide"}}, true},
		{Command{Op: OpLayout, Target: 1}, false},
		{Command{Op: OpLayout, Args: map[string]string{ArgName: "ide"}}, false},
		{Command{Op: OpOpen, Args: map[string]string{ArgKind: "files"}}, false},
		{Command{Op: OpOpen, Target: 1}, false},
		{Command{Op: OpOpen, Target: 1, Args: map[string]string{ArgKind: PaneTerminal}}, true},
		{Command{Op: OpOpen, Target: 1, Args: map[string]string{ArgKind: "files", ArgAgent: AgentClaude}}, false},
		{Command{Op: OpOpenFile, Target: 1, Args: map[string]string{ArgPath: "a/b.go"}}, true},
		{Command{Op: OpOpenFile, Target: 1, Args: map[string]string{ArgPath: "a/b.go", ArgLine: "12"}}, true},
		{Command{Op: OpOpenFile, Target: 1, Args: map[string]string{ArgPath: "a/b.go", ArgLine: "0"}}, false},
		{Command{Op: OpOpenFile, Target: 1, Args: map[string]string{ArgPath: "a/b.go", ArgLine: "x"}}, false},
		{Command{Op: OpOpenFile, Target: 1}, false},
		{Command{Op: OpOpenFile, Args: map[string]string{ArgPath: "a/b.go"}}, false},
	}
	for _, tt := range tests {
		err := tt.cmd.Validate()
		if (err == nil) != tt.ok || (err != nil && !errors.Is(err, ErrInvalidCommand)) {
			t.Errorf("%+v.Validate() = %v, want ok=%v", tt.cmd, err, tt.ok)
		}
	}
}

func TestCommandCells(t *testing.T) {
	c := Command{Op: OpResize, Target: 1, Args: map[string]string{ArgDir: DirLeft, ArgCells: "7"}}
	if n := c.Cells(); n != 7 {
		t.Fatalf("Cells() = %d, want 7", n)
	}
}

func TestValidateMove(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   int
		args map[string]string
		ok   bool
	}{
		{"edge", 1, map[string]string{ArgDir: DirLeft}, true},
		{"beside", 1, map[string]string{ArgDir: DirDown, ArgWith: "2"}, true},
		{"missing target", 0, map[string]string{ArgDir: DirLeft}, false},
		{"missing side", 1, map[string]string{ArgWith: "2"}, false},
		{"invalid side", 1, map[string]string{ArgDir: "center"}, false},
		{"same pane", 1, map[string]string{ArgDir: DirRight, ArgWith: "1"}, false},
		{"zero partner", 1, map[string]string{ArgDir: DirRight, ArgWith: "0"}, false},
		{"bad partner", 1, map[string]string{ArgDir: DirRight, ArgWith: "2.5"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := Command{Op: OpMove, Target: tc.id, Args: tc.args}
			err := cmd.Validate()
			if (tc.ok && err != nil) || (!tc.ok && !errors.Is(err, ErrInvalidCommand)) {
				t.Fatalf("Validate = %v; valid = %t", err, tc.ok)
			}
		})
	}
}

func TestValidateSwapWithPartner(t *testing.T) {
	for _, tc := range []struct {
		args    map[string]string
		partner int
		ok      bool
	}{
		{map[string]string{ArgWith: "2"}, 2, true},
		{map[string]string{ArgDir: DirLeft}, 0, true},
		{nil, 0, false},
		{map[string]string{ArgWith: "2", ArgDir: DirRight}, 2, false},
		{map[string]string{ArgWith: "-1"}, 0, false},
		{map[string]string{ArgWith: "bad"}, 0, false},
	} {
		cmd := Command{Op: OpSwap, Target: 1, Args: tc.args}
		err := cmd.Validate()
		if (tc.ok && err != nil) || (!tc.ok && !errors.Is(err, ErrInvalidCommand)) || cmd.With() != tc.partner {
			t.Errorf("args %v: Validate = %v, With = %d; valid = %t, partner = %d", tc.args, err, cmd.With(), tc.ok, tc.partner)
		}
	}
}
