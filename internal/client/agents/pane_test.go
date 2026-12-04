package agents

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

func agentsPaneBoard() *Board {
	b := NewBoard("work", true, clock())
	b.SetAgents([]api.AgentInfo{
		{Session: "work", Window: 1, WindowName: "planner", Pane: 2, Kind: api.AgentKindClaudeCode, Folder: "/home/em/snow", State: api.AgentIdle, Doing: "Bash", Since: base.Add(-3 * time.Minute)},
		{Session: "work", Window: 2, WindowName: "chat", Pane: 4, Kind: api.AgentKindChat, Folder: "/home/em/snow/.worktrees/fix-12", State: api.AgentWorking, Since: base.Add(-40 * time.Second), Model: "anthropic/claude-sonnet-5-5", Cost: 0.88},
		{Session: "work", Window: 3, WindowName: "reviewer", Pane: 6, Kind: api.AgentKindClaudeCode, Folder: "/home/em/snow", Branch: "agent/1", Role: "reviewer", PermissionMode: "plan", ReadOnly: true, State: api.AgentNeedsYou, Since: base.Add(-2 * time.Hour)},
	})
	return b
}

func TestAgentsPaneRows(t *testing.T) {
	b := agentsPaneBoard()
	lines := b.Lines(theme.Default(), 120, 10)
	want, _ := ui.ListRows(theme.Default(), ui.ListOptions{Items: b.items(theme.Default().Glyphs), Selected: b.index(), Width: 120, Height: 8})
	got := strings.Join(lines[1:4], "\n")
	if got != want {
		t.Fatalf("pane rows do not match the popup rows:\n%s\nwant:\n%s", got, want)
	}
}

func TestAgentsPaneGolden(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			lines := agentsPaneBoard().Lines(theme.Default(), size[0], size[1])
			if len(lines) != size[1] {
				t.Fatalf("got %d rows, want %d", len(lines), size[1])
			}
			for i, line := range lines {
				if got := ansi.StringWidth(line); got > size[0] {
					t.Fatalf("row %d is %d cells wide, want at most %d: %q", i, got, size[0], line)
				}
			}
			golden.RequireEqual(t, strings.Join(lines, "\n"))
		})
	}
}

func TestAgentsPaneNarrowGolden(t *testing.T) {
	lines := agentsPaneBoard().Lines(theme.Default(), 36, 20)
	view := ansi.Strip(strings.Join(lines, "\n"))
	if strings.Contains(view, "3m") || strings.Contains(view, "40s") || strings.Contains(view, "2h") || strings.Contains(view, "fix-12") {
		t.Fatalf("narrow pane shows hidden time or folder cells:\n%s", view)
	}
	if !strings.Contains(view, "$0.88 est.") {
		t.Fatalf("narrow pane hides the chat cost:\n%s", view)
	}
	for _, want := range []string{"○ idle: Bash", "◐ working", "● needs you"} {
		if !strings.Contains(view, want) {
			t.Fatalf("narrow pane hides state %q:\n%s", want, view)
		}
	}
	for i, line := range lines {
		if got := ansi.StringWidth(line); got > 36 {
			t.Fatalf("row %d is %d cells wide, want at most 36: %q", i, got, line)
		}
	}
	golden.RequireEqual(t, strings.Join(lines, "\n"))
}

// TestPaneKeepsEstimateAndStateWithoutTasks: a chat row keeps its estimate and
// every agent keeps its state word at medium widths, even with no tasks and a
// long window name.
func TestPaneKeepsEstimateAndStateWithoutTasks(t *testing.T) {
	for _, width := range []int{40, 60, 80} {
		t.Run(fmt.Sprintf("width-%d", width), func(t *testing.T) {
			agents := three()
			agents[2].WindowName = "a-very-long-window-name"
			b := NewBoard("work", true, clock())
			b.SetAgents(agents)
			view := ansi.Strip(strings.Join(b.Lines(theme.Default(), width, 12), "\n"))
			lines := strings.Split(view, "\n")
			chat := lineContaining(lines, "working")
			if !strings.Contains(chat, "$0.88 est.") {
				t.Fatalf("chat row lost its estimate:\n%s", view)
			}
			for _, state := range []string{"idle", "needs you"} {
				if !strings.Contains(view, state) {
					t.Fatalf("state %q is cut:\n%s", state, view)
				}
			}
		})
	}
}
